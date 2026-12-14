// Comando vereda: cria aplicações e comandos com o bake do framework.
//
//	go run github.com/gabrielsouto/vereda/cmd/vereda bake project minhaapp --module example.com/minhaapp
//	go run github.com/gabrielsouto/vereda/cmd/vereda bake command "report daily"
//
// O "bake all", que lê o esquema do banco, fica no executável de cada
// aplicação, que conhece os drivers dela (veja examples/cms/cmd/bake).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/gabrielsouto/vereda/bake"
	"github.com/gabrielsouto/vereda/command"
	"github.com/gabrielsouto/vereda/console"
)

func newProgram() (*console.Program, error) {
	program := console.New("vereda")
	if err := command.Version(program); err != nil {
		return nil, err
	}
	if err := command.Benchmark(program); err != nil {
		return nil, err
	}
	if err := command.Check(program); err != nil {
		return nil, err
	}
	return program, bake.Register(program, bake.CLI{})
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	program, err := newProgram()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(console.ExitError)
	}
	code := program.ExecuteCLI(ctx, os.Args[1:], console.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	stop()
	os.Exit(code)
}
