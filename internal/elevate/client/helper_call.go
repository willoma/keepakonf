package client

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/elevate"
)

// call sends one request and waits for its final reply, forwarding
// progress updates and canceling the helper's op when ctx ends.
func (helper *Helper) call(
	ctx context.Context,
	kind elevate.MessageKind,
	operation *elevate.SysOp,
	progress elevate.ProgressFunc,
) (elevate.Message, error) {
	if err := ctx.Err(); err != nil {
		return elevate.Message{}, err
	}

	operationID, replies := helper.register()

	defer helper.unregister(operationID)

	if err := helper.write(elevate.Message{Kind: kind, ID: operationID, Op: operation}); err != nil {
		return elevate.Message{}, err
	}

	return helper.waitReply(ctx, operationID, replies, progress)
}

// waitReply waits for the final reply, forwarding progress updates and
// canceling the operation when ctx ends.
func (helper *Helper) waitReply(
	ctx context.Context,
	operationID uint64,
	replies <-chan elevate.Message,
	progress elevate.ProgressFunc,
) (elevate.Message, error) {
	stopCancel := context.AfterFunc(ctx, func() {
		//nolint:errcheck // best-effort cancel; helper exit also cancels
		_ = helper.write(elevate.Message{Kind: elevate.CancelKind, ID: operationID})
	})

	defer stopCancel()

	for {
		select {
		case msg := <-replies:
			final, err := deliverReply(msg, progress)
			if err != nil {
				return elevate.Message{}, err
			}

			if final {
				return msg, nil
			}
		case <-helper.done:
			return elevate.Message{}, helper.readerErr()
		}
	}
}

// deliverReply reports whether msg ends the call, forwarding progress
// updates along the way.
//
//nolint:exhaustive // helper replies are a protocol boundary; wrong-direction or unknown kinds are errors
func deliverReply(msg elevate.Message, progress elevate.ProgressFunc) (bool, error) {
	switch msg.Kind {
	case elevate.ProgressKind:
		if progress != nil && msg.Progress != nil {
			progress(*msg.Progress)
		}

		return false, nil
	case elevate.VerdictKind, elevate.AppliedKind, elevate.BadRequestKind:
		return true, nil
	default:
		return false, unexpectedReply(msg)
	}
}

// write encodes one message under the write lock.
func (helper *Helper) write(msg elevate.Message) error {
	helper.writeMu.Lock()
	defer helper.writeMu.Unlock()

	if err := helper.encoder.Encode(msg); err != nil {
		return fmt.Errorf("cannot write helper request: %w", err)
	}

	return nil
}

// register allocates an operation ID and its reply channel.
func (helper *Helper) register() (operationID uint64, replies chan elevate.Message) {
	helper.mu.Lock()
	defer helper.mu.Unlock()

	helper.nextID++

	replies = make(chan elevate.Message, 16)
	helper.pending[helper.nextID] = replies

	return helper.nextID, replies
}

// unregister removes the operation's reply channel.
func (helper *Helper) unregister(id uint64) {
	helper.mu.Lock()
	defer helper.mu.Unlock()

	delete(helper.pending, id)
}

// readLoop decodes helper messages and routes them to waiting calls.
func (helper *Helper) readLoop() {
	defer close(helper.done)

	for {
		var msg elevate.Message

		if err := helper.decoder.Decode(&msg); err != nil {
			helper.setReadErr(err)

			return
		}

		helper.dispatch(msg)
	}
}

// setReadErr records why the helper stream ended.
func (helper *Helper) setReadErr(err error) {
	helper.mu.Lock()
	defer helper.mu.Unlock()

	if errors.Is(err, io.EOF) {
		helper.readErr = errHelperExited

		return
	}

	helper.readErr = fmt.Errorf("cannot decode helper reply: %w", err)
}

// dispatch routes one helper message to its operation's reply channel.
func (helper *Helper) dispatch(msg elevate.Message) {
	helper.mu.Lock()

	replies := helper.pending[msg.ID]
	helper.mu.Unlock()

	if replies != nil {
		replies <- msg
	}
}

// readerErr returns why the helper stream ended.
func (helper *Helper) readerErr() error {
	helper.mu.Lock()
	defer helper.mu.Unlock()

	if helper.readErr == nil {
		panic("elevate: helper stream ended without an error")
	}

	return helper.readErr
}
