package server

import (
	"context"
	"fmt"

	"github.com/willoma/keepakonf/internal/elevate"
)

// dispatch routes one incoming message.
//
//nolint:exhaustive // stdin is a protocol boundary; unknown or wrong-direction kinds get bad_request
func (srv *server) dispatch(ctx context.Context, msg elevate.Message) {
	switch msg.Kind {
	case elevate.CheckKind:
		if srv.validOp(msg) {
			srv.startOp(ctx, msg, srv.handleCheck)
		}
	case elevate.ApplyKind:
		if srv.validOp(msg) {
			srv.startOp(ctx, msg, srv.handleApply)
		}
	case elevate.InstallPolicyKind:
		srv.startOp(ctx, msg, srv.handleInstallPolicy)
	case elevate.CancelKind:
		srv.cancelOp(msg.ID)
	default:
		srv.badRequest(msg, fmt.Sprintf("unexpected message kind %q", msg.Kind))
	}
}

// validOp validates the operation on a boundary request, emitting a
// bad-request reply when it is missing or unknown.
func (srv *server) validOp(msg elevate.Message) bool {
	if msg.Op == nil {
		srv.badRequest(msg, errMissingOp.Error())

		return false
	}

	if msg.Op.Kind != elevate.FullCopy {
		srv.badRequest(msg, fmt.Sprintf("unknown system operation kind %q", msg.Op.Kind))

		return false
	}

	return true
}

// startOp runs one operation in its own goroutine with a cancelable
// context.
func (srv *server) startOp(
	ctx context.Context,
	msg elevate.Message,
	handle func(context.Context, elevate.Message),
) {
	reqCtx, cancel := context.WithCancel(ctx)

	srv.mutex.Lock()

	srv.cancels[msg.ID] = cancel
	srv.mutex.Unlock()

	srv.waitGroup.Go(func() {
		defer func() {
			srv.mutex.Lock()
			delete(srv.cancels, msg.ID)
			srv.mutex.Unlock()

			cancel()
		}()

		handle(reqCtx, msg)
	})
}

// handleCheck checks one operation and emits its verdict.
func (srv *server) handleCheck(ctx context.Context, msg elevate.Message) {
	verdict := msg.Op.Check(ctx)
	srv.emit(elevate.Message{Kind: elevate.VerdictKind, ID: msg.ID, Verdict: &verdict})
}

// handleApply applies one operation and emits its result.
func (srv *server) handleApply(ctx context.Context, msg elevate.Message) {
	progress := func(update elevate.Progress) {
		srv.emit(elevate.Message{Kind: elevate.ProgressKind, ID: msg.ID, Progress: &update})
	}

	srv.emit(elevate.Message{Kind: elevate.AppliedKind, ID: msg.ID, Error: errorText(msg.Op.Apply(ctx, progress))})
}

// handleInstallPolicy writes the polkit action and emits its result.
func (srv *server) handleInstallPolicy(_ context.Context, msg elevate.Message) {
	srv.emit(elevate.Message{Kind: elevate.AppliedKind, ID: msg.ID, Error: errorText(installPolicy())})
}

// cancelOp cancels the operation with id, when active.
func (srv *server) cancelOp(id uint64) {
	srv.mutex.Lock()

	cancel := srv.cancels[id]
	srv.mutex.Unlock()

	if cancel != nil {
		cancel()
	}
}

// badRequest emits a bad-request reply for msg.
func (srv *server) badRequest(msg elevate.Message, text string) {
	srv.emit(elevate.Message{Kind: elevate.BadRequestKind, ID: msg.ID, Error: text})
}

// emit queues a message for the writer, preferring final replies even
// after cancellation.
func (srv *server) emit(msg elevate.Message) {
	select {
	case srv.out <- msg:
	case <-srv.ctx.Done():
		select {
		case srv.out <- msg:
		default:
		}
	}
}

// errorText returns err's message, or "" for nil.
func errorText(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
