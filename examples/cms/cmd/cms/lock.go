package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gabrielsouto/vereda/console"
	"github.com/gabrielsouto/vereda/examples/cms/data"
	"github.com/gabrielsouto/vereda/lock"
)

// Comandos de lock, iguais aos LockHoldCommand, LockStatusCommand e
// LockReleaseCommand da referência. Os prazos são em segundos inteiros, como
// na API do Cake\Lock.
func registerLock(app *console.Program) error {
	resource := console.Argument{Name: "resource", Help: "Nome do recurso", Required: true}
	seconds := func(name, help, value string) console.Option {
		return console.Option{Name: name, Help: help + " (segundos)", Default: value}
	}
	commands := []console.Command{
		{
			Name: "lock hold", Summary: "Adquire o lock, segura e executa o trabalho protegido.",
			Arguments: []console.Argument{resource},
			Options: []console.Option{
				seconds("ttl", "Prazo do lock", "30"), seconds("hold", "Tempo segurando antes do trabalho", "0"),
				seconds("wait", "Espera máxima pela aquisição", "0"),
				{Name: "work", Help: "Arquivo onde o trabalho protegido acrescenta uma linha"},
				{Name: "label", Help: "Linha gravada pelo trabalho", Default: "work"},
			},
			Run: withLocks(hold),
		},
		{
			Name: "lock status", Summary: "Informa se o recurso está com um titular.",
			Arguments: []console.Argument{resource},
			Run: withLocks(func(ctx context.Context, locks *lock.Locker, i *console.Invocation) error {
				held, err := locks.IsLocked(ctx, i.Argument("resource"))
				if err != nil {
					return err
				}
				return say(i, map[bool]string{true: "locked", false: "free"}[held])
			}),
		},
		{
			Name: "lock release", Summary: "Libera o lock com o token do titular.",
			Arguments: []console.Argument{resource},
			Options:   []console.Option{{Name: "token", Help: "Token devolvido na aquisição", Default: ""}},
			Run: withLocks(func(ctx context.Context, locks *lock.Locker, i *console.Invocation) error {
				ok, err := locks.Claim(i.Argument("resource"), i.Option("token")).Release(ctx)
				if err != nil {
					return err
				}
				return say(i, map[bool]string{true: "released", false: "release refused"}[ok])
			}),
		},
	}
	for _, c := range commands {
		if err := app.Register(c); err != nil {
			return err
		}
	}
	return nil
}

func withLocks(run func(context.Context, *lock.Locker, *console.Invocation) error) func(context.Context, *console.Invocation) error {
	return func(ctx context.Context, invocation *console.Invocation) error {
		db, err := data.Open(ctx)
		if err != nil {
			return err
		}
		defer db.DB.Close()
		return run(ctx, db.Locks(), invocation)
	}
}

func say(i *console.Invocation, line string) error {
	_, err := fmt.Fprintln(i.Out(), line)
	return err
}

func secondsOption(i *console.Invocation, name string) (time.Duration, error) {
	n, err := strconv.Atoi(i.Option(name))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("--%s espera segundos inteiros, recebeu %q", name, i.Option(name))
	}
	return time.Duration(n) * time.Second, nil
}

func hold(ctx context.Context, locks *lock.Locker, i *console.Invocation) error {
	var durations [3]time.Duration
	for n, name := range []string{"ttl", "hold", "wait"} {
		d, err := secondsOption(i, name)
		if err != nil {
			return err
		}
		durations[n] = d
	}
	ttl, holding, wait := durations[0], durations[1], durations[2]
	if ttl == 0 {
		return fmt.Errorf("--ttl deve ser positivo")
	}
	acquired, err := locks.AcquireWait(ctx, i.Argument("resource"), ttl, wait)
	if err != nil {
		return err
	}
	if acquired == nil {
		return say(i, "busy")
	}
	if err := say(i, "acquired "+acquired.Token); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(holding):
	}
	// O titular confirma a posse antes do trabalho: se o prazo venceu e
	// outro processo adquiriu o lock, a renovação falha e nada é gravado.
	kept, err := acquired.Refresh(ctx, ttl)
	if err != nil {
		return err
	}
	if !kept {
		say(i, "lost")
	} else if path := i.Option("work"); path != "" {
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(file, i.Option("label"))
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		say(i, "worked")
	}
	released, err := acquired.Release(ctx)
	if err != nil {
		return err
	}
	return say(i, map[bool]string{true: "released", false: "release refused"}[released])
}
