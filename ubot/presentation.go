package ubot

import (
	"fmt"
	"slices"
	"time"

	tg "github.com/xAmarnath/gogram/telegram"

	"yukkimusic/ntgcalls"
)

func (ctx *Context) joinPresentation(chatID int64, join bool) error {
	defer func() {
		ctx.waitConnectMutex.Lock()
		delete(ctx.waitConnect, chatID)
		ctx.waitConnectMutex.Unlock()
	}()

	connectionMode, err := ctx.binding.GetConnectionMode(chatID)
	if err != nil {
		return err
	}

	if connectionMode == ntgcalls.StreamConnection {
		ctx.pendingConnectionsMutex.Lock()
		if ctx.pendingConnections[chatID] != nil {
			ctx.pendingConnections[chatID].Presentation = join
		}
		ctx.pendingConnectionsMutex.Unlock()
		return nil
	}

	if connectionMode != ntgcalls.RTCConnection {
		return nil
	}

	if join {
		ctx.presentationsMutex.Lock()
		alreadyPresenting := slices.Contains(ctx.presentations, chatID)
		ctx.presentationsMutex.Unlock()

		if alreadyPresenting {
			return nil
		}

		ctx.waitConnectMutex.Lock()
		waitChan := make(chan error, 1)
		ctx.waitConnect[chatID] = waitChan
		ctx.waitConnectMutex.Unlock()

		defer func() {
			ctx.waitConnectMutex.Lock()
			delete(ctx.waitConnect, chatID)
			ctx.waitConnectMutex.Unlock()
		}()

		jsonParams, err := ctx.binding.InitPresentation(chatID)
		if err != nil {
			return err
		}

		ctx.inputGroupCallsMutex.RLock()
		inputGroupCall := ctx.inputGroupCalls[chatID]
		ctx.inputGroupCallsMutex.RUnlock()

		resultParams := "{\"transport\": null}"
		callResRaw, err := ctx.app.PhoneJoinGroupCallPresentation(
			inputGroupCall,
			&tg.DataJson{
				Data: jsonParams,
			},
		)
		if err != nil {
			return err
		}

		if callRes, ok := callResRaw.(*tg.UpdatesObj); ok {
			for _, u := range callRes.Updates {
				if update, ok := u.(*tg.UpdateGroupCallConnection); ok {
					resultParams = update.Params.Data
				}
			}
		}

		err = ctx.binding.Connect(chatID, resultParams, true)
		if err != nil {
			return err
		}

		select {
		case err := <-waitChan:
			if err != nil {
				return err
			}
		case <-time.After(20 * time.Second):
			return fmt.Errorf("%w: presentation timeout", ErrConnectionTimeout)
		}

		ctx.presentationsMutex.Lock()
		ctx.presentations = append(ctx.presentations, chatID)
		ctx.presentationsMutex.Unlock()

	} else {
		// Leave presentation
		ctx.presentationsMutex.Lock()
		isPresenting := slices.Contains(ctx.presentations, chatID)
		if isPresenting {
			ctx.presentations = slices.DeleteFunc(ctx.presentations, func(id int64) bool {
				return id == chatID
			})
		}
		ctx.presentationsMutex.Unlock()

		if !isPresenting {
			return nil
		}

		err = ctx.binding.StopPresentation(chatID)
		if err != nil {
			return err
		}

		ctx.inputGroupCallsMutex.RLock()
		inputGroupCall := ctx.inputGroupCalls[chatID]
		ctx.inputGroupCallsMutex.RUnlock()

		_, err = ctx.app.PhoneLeaveGroupCallPresentation(inputGroupCall)
		if err != nil {
			return err
		}
	}

	return nil
}
