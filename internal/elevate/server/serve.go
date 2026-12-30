package server

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/willoma/keepakonf/internal/elevate"
)

// server is one helper serve session — concurrent operations with a single
// serialized writer.
type server struct {
	//nolint:containedctx // server holds the run context for its goroutines
	ctx       context.Context
	cancel    context.CancelFunc
	out       chan elevate.Message
	waitGroup sync.WaitGroup
	mutex     sync.Mutex
	cancels   map[uint64]context.CancelFunc
	writeErr  error
}

// Serve runs the helper's half — `keepakonf --system-helper`. Decodes
// messages on stdin, runs operations concurrently, and writes progress and
// replies on stdout until EOF. Runs elevated; never touches the config
// source.
func Serve(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) int {
	rootCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	srv := &server{
		ctx:     rootCtx,
		cancel:  cancel,
		out:     make(chan elevate.Message, 16),
		cancels: map[uint64]context.CancelFunc{},
	}

	writerDone := make(chan struct{})

	go srv.writeLoop(stdout, writerDone)

	messages, decodeErr := decodeLoop(rootCtx, stdin)

	code := srv.run(rootCtx, messages, decodeErr, stderr)

	cancel()
	srv.waitGroup.Wait()
	close(srv.out)
	<-writerDone

	if srv.writeErr != nil {
		return 2
	}

	return code
}

// writeLoop encodes messages until out closes or a write fails.
func (srv *server) writeLoop(w io.Writer, done chan<- struct{}) {
	defer close(done)

	encoder := gob.NewEncoder(w)

	for msg := range srv.out {
		if err := encoder.Encode(msg); err != nil {
			srv.writeErr = err
			srv.cancel()

			return
		}
	}
}

// decodeLoop decodes messages until stdin ends or the context is done.
func decodeLoop(ctx context.Context, r io.Reader) (messages <-chan elevate.Message, errs <-chan error) {
	messageCh := make(chan elevate.Message)
	errCh := make(chan error, 1)

	go func() {
		decoder := gob.NewDecoder(r)

		for {
			var msg elevate.Message

			if err := decoder.Decode(&msg); err != nil {
				errCh <- err

				return
			}

			select {
			case messageCh <- msg:
			case <-ctx.Done():
				return
			}
		}
	}()

	return messageCh, errCh
}

// run dispatches incoming messages until stdin ends, the context is done,
// or decoding fails.
func (srv *server) run(
	ctx context.Context,
	messages <-chan elevate.Message,
	decodeErr <-chan error,
	stderr io.Writer,
) int {
	for {
		select {
		case msg := <-messages:
			srv.dispatch(ctx, msg)
		case err := <-decodeErr:
			if errors.Is(err, io.EOF) {
				return 0
			}

			//nolint:errcheck // best-effort write to stderr; nothing left to do
			_, _ = fmt.Fprintln(stderr, "keepakonf: system helper: "+err.Error())

			return 2
		case <-srv.ctx.Done():
			return 0
		}
	}
}
