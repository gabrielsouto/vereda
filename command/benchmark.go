package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
)

// Benchmark registra uma sondagem HTTP sequencial com orçamento total, como
// o comando benchmark do Debug Kit. Mede a leitura da resposta inteira.
func Benchmark(app *console.Program) error {
	return app.Register(console.Command{
		Name: "benchmark", Summary: "Mede requisições HTTP sequenciais a uma URL absoluta.",
		Arguments: []console.Argument{{Name: "url", Required: true, Help: "URL HTTP ou HTTPS"}},
		Options: []console.Option{
			{Name: "n", Default: "10", Help: "Número máximo de requisições"},
			{Name: "t", Default: "100", Help: "Tempo máximo total em segundos"},
			{Name: "quiet", Short: "q", Boolean: true, Help: "Oculta o relatório"},
			{Name: "verbose", Short: "v", Boolean: true, Help: "Mostra a URL antes do relatório"},
		},
		Run: func(ctx context.Context, i *console.Invocation) error {
			count, err := strconv.Atoi(i.Option("n"))
			if err != nil || count < 2 {
				return fmt.Errorf("--n exige pelo menos duas requisições para calcular o desvio amostral")
			}
			seconds, err := strconv.ParseFloat(i.Option("t"), 64)
			if err != nil || math.IsNaN(seconds) || seconds < 1 || seconds >= float64(math.MaxInt64)/float64(time.Second) {
				return fmt.Errorf("--t exige pelo menos um segundo")
			}
			target, err := url.Parse(i.Argument("url"))
			if err != nil || target.Hostname() == "" || target.User != nil || (target.Scheme != "http" && target.Scheme != "https") {
				return fmt.Errorf("informe uma URL HTTP ou HTTPS absoluta")
			}
			bounded, cancel := context.WithTimeout(ctx, time.Duration(seconds*float64(time.Second)))
			defer cancel()
			out := i.Out()
			if i.Bool("quiet") {
				out = io.Discard
			} else if i.Bool("verbose") {
				if _, err := fmt.Fprintln(out, "URL:", target.Redacted()); err != nil {
					return err
				}
			}
			return measureRequests(ctx, bounded, target.String(), count, out)
		},
	})
}

func measureRequests(parent, bounded context.Context, target string, count int, out io.Writer) error {
	var duration, mean, sumSquares float64
	minTime, maxTime := math.Inf(1), 0.0
	completed := 0
	for completed < count {
		if completed > 0 && secondsLeft(bounded) < time.Second {
			break
		}
		elapsed, err := timedGET(bounded, target)
		if err != nil {
			if parent.Err() == nil && errors.Is(bounded.Err(), context.DeadlineExceeded) && completed > 0 {
				break
			}
			return err
		}
		completed++
		duration += elapsed
		minTime, maxTime = min(minTime, elapsed), max(maxTime, elapsed)
		delta := elapsed - mean
		mean += delta / float64(completed)
		sumSquares += delta * (elapsed - mean)
	}
	if completed < 2 {
		return errors.New("tempo insuficiente para completar duas requisições")
	}
	deviation := math.Sqrt(sumSquares / float64(completed-1))
	_, err := fmt.Fprintf(out, "Requisições concluídas: %d\nTempo medido: %.6f s\nRequisições por segundo: %.3f\n"+
		"Média: %.6f s\nDesvio padrão amostral: %.6f s\nMenor: %.6f s\nMaior: %.6f s\n",
		completed, duration, float64(completed)/duration, mean, deviation, minTime, maxTime)
	return err
}

func secondsLeft(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return math.MaxInt64
	}
	return time.Until(deadline)
}

func timedGET(ctx context.Context, target string) (float64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	request.Close = true
	start := time.Now()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, fmt.Errorf("o servidor respondeu HTTP %d", response.StatusCode)
	}
	_, err = io.Copy(io.Discard, response.Body)
	return time.Since(start).Seconds(), err
}
