package ubot

import (
	"fmt"
	"slices"
	"time"

	tg "github.com/xAmarnath/gogram/telegram"

	"yukkimusic/ntgcalls"
)

func (ctx *Context) connectCall(
	chatID int64,
	mediaDescription ntgcalls.MediaDescription,
	jsonParams string,
	conference bool,
	lastBlock []byte,
) error {
	ctx.waitConnectMutex.Lock()
	waitChan := make(chan error, 1)
	ctx.waitConnect[chatID] = waitChan
	ctx.waitConnectMutex.Unlock()

	defer func() {
		ctx.waitConnectMutex.Lock()
		delete(ctx.waitConnect, chatID)
		ctx.waitConnectMutex.Unlock()

		ctx.pendingConnectionsMutex.Lock()
		delete(ctx.pendingConnections, chatID)
		ctx.pendingConnectionsMutex.Unlock()
	}()

	if conference {
		self := ctx.getSelf()
		if self == nil {
			return fmt.Errorf("self user unavailable")
		}
		if lastBlock == nil {
			if err := ctx.binding.CreateP2PCall(chatID); err != nil {
				return err
			}
		}
		conferenceParams, err := ctx.binding.InitConference(chatID, self.ID, lastBlock)
		if err != nil {
			_ = ctx.binding.Stop(chatID)
			return err
		}
		if lastBlock == nil {
			if err = ctx.binding.SetStreamSources(chatID, ntgcalls.CaptureStream, mediaDescription); err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
		}
		state, err := ctx.binding.GetState(chatID)
		if err != nil {
			_ = ctx.binding.Stop(chatID)
			return err
		}

		var rawUpdates []tg.Update
		if lastBlock == nil {
			params := &tg.PhoneCreateConferenceCallParams{
				Muted:        false,
				VideoStopped: state.VideoStopped,
				Join:         true,
				RandomID:     int32(tg.GenRandInt()),
				Block:        conferenceParams.Block,
				Params: &tg.DataJson{
					Data: conferenceParams.Payload,
				},
			}
			if len(conferenceParams.PublicKey) > 0 {
				params.PublicKey = tg.NewInt256(conferenceParams.PublicKey)
			}
			callResRaw, err := ctx.app.PhoneCreateConferenceCall(params)
			if err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
			if callRes, ok := callResRaw.(*tg.UpdatesObj); ok {
				rawUpdates = callRes.Updates
			}
		} else {
			inputCall, err := ctx.GetInputGroupCall(chatID)
			if err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
			params := &tg.PhoneJoinGroupCallParams{
				Muted:        false,
				VideoStopped: state.VideoStopped,
				Call:         inputCall,
				JoinAs:       ctx.selfInputPeer(),
				Block:        conferenceParams.Block,
				Params: &tg.DataJson{
					Data: conferenceParams.Payload,
				},
			}
			if len(conferenceParams.PublicKey) > 0 {
				params.PublicKey = tg.NewInt256(conferenceParams.PublicKey)
			}
			callResRaw, err := ctx.app.PhoneJoinGroupCall(params)
			if err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
			if callRes, ok := callResRaw.(*tg.UpdatesObj); ok {
				rawUpdates = callRes.Updates
			}
		}

		resultParams := "{\"transport\": null}"
		for _, u := range rawUpdates {
			switch update := u.(type) {
			case *tg.UpdateGroupCall:
				if groupCall, ok := update.Call.(*tg.GroupCallObj); ok {
					ctx.inputGroupCallsMutex.Lock()
					ctx.inputGroupCalls[chatID] = &tg.InputGroupCallObj{
						ID:         groupCall.ID,
						AccessHash: groupCall.AccessHash,
					}
					ctx.inputGroupCallsMutex.Unlock()
				}
			case *tg.UpdateGroupCallConnection:
				resultParams = update.Params.Data
			case *tg.UpdateGroupCallEncryptedMessage:
				ctx.encryptedCallMessageReceived(chatID, update.FromID, update.EncryptedMessage)
			}
		}

		if lastBlock == nil {
			inputCall, err := ctx.GetInputGroupCall(chatID)
			if err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
			inputUser, err := ctx.app.GetSendableUser(chatID)
			if err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
			if _, err = ctx.app.PhoneInviteConferenceCallParticipant(
				!state.VideoStopped,
				inputCall,
				inputUser,
			); err != nil {
				_ = ctx.binding.Stop(chatID)
				return err
			}
		}

		if err = ctx.binding.Connect(chatID, resultParams, false); err != nil {
			return err
		}

	} else if chatID >= 0 {
		// P2P call handling
		defer func() {
			ctx.p2pConfigsMutex.Lock()
			delete(ctx.p2pConfigs, chatID)
			ctx.p2pConfigsMutex.Unlock()
		}()

		// Get or create P2P config
		ctx.p2pConfigsMutex.Lock()
		p2pConfig := ctx.p2pConfigs[chatID]
		ctx.p2pConfigsMutex.Unlock()

		if p2pConfig == nil {
			var err error
			p2pConfig, err = ctx.newP2PConfig(nil)
			if err != nil {
				return err
			}
			ctx.p2pConfigsMutex.Lock()
			ctx.p2pConfigs[chatID] = p2pConfig
			ctx.p2pConfigsMutex.Unlock()
		}

		err := ctx.binding.CreateP2PCall(chatID)
		if err != nil {
			return err
		}

		err = ctx.binding.SetStreamSources(
			chatID,
			ntgcalls.CaptureStream,
			mediaDescription,
		)
		if err != nil {
			return err
		}

		ctx.p2pConfigsMutex.Lock()
		dhConfig := ntgcalls.DhConfig{
			G:      p2pConfig.DHConfig.G,
			P:      p2pConfig.DHConfig.P,
			Random: p2pConfig.DHConfig.Random,
		}
		gaOrB := p2pConfig.GAorB
		ctx.p2pConfigsMutex.Unlock()

		newGAorB, err := ctx.binding.InitExchange(chatID, dhConfig, gaOrB)
		if err != nil {
			return err
		}

		ctx.p2pConfigsMutex.Lock()
		p2pConfig.GAorB = newGAorB
		ctx.p2pConfigsMutex.Unlock()

		protocolRaw, err := ntgcalls.GetProtocol()
		if err != nil {
			return err
		}
		protocol := &tg.PhoneCallProtocol{
			UdpP2P:          protocolRaw.UDPP2P,
			UdpReflector:    protocolRaw.UDPReflector,
			MinLayer:        protocolRaw.MinLayer,
			MaxLayer:        protocolRaw.MaxLayer,
			LibraryVersions: protocolRaw.Versions,
		}

		userID, err := ctx.app.GetSendableUser(chatID)
		if err != nil {
			return err
		}

		ctx.inputCallsMutex.RLock()
		inputCall := ctx.inputCalls[chatID]
		ctx.inputCallsMutex.RUnlock()

		ctx.p2pConfigsMutex.RLock()
		isOutgoing := p2pConfig.IsOutgoing
		gaOrBHash := p2pConfig.GAorB
		ctx.p2pConfigsMutex.RUnlock()

		if isOutgoing {
			_, err = ctx.app.PhoneRequestCall(
				&tg.PhoneRequestCallParams{
					Protocol: protocol,
					UserID:   userID,
					GAHash:   gaOrBHash,
					RandomID: int32(tg.GenRandInt()),
					Video: mediaDescription.Camera != nil ||
						mediaDescription.Screen != nil,
				},
			)
			if err != nil {
				return err
			}
		} else {
			_, err = ctx.app.PhoneAcceptCall(
				inputCall,
				gaOrBHash,
				protocol,
			)
			if err != nil {
				return err
			}
		}

		select {
		case err = <-p2pConfig.WaitData:
			if err != nil {
				return err
			}
		case <-time.After(10 * time.Second):
			return fmt.Errorf("timed out waiting for an answer")
		}

		ctx.p2pConfigsMutex.RLock()
		gaOrB = p2pConfig.GAorB
		fingerprint := p2pConfig.KeyFingerprint
		ctx.p2pConfigsMutex.RUnlock()

		res, err := ctx.binding.ExchangeKeys(chatID, gaOrB, fingerprint)
		if err != nil {
			return err
		}

		ctx.p2pConfigsMutex.RLock()
		isOutgoing = p2pConfig.IsOutgoing
		ctx.p2pConfigsMutex.RUnlock()

		if isOutgoing {
			confirmRes, err := ctx.app.PhoneConfirmCall(
				inputCall,
				res.GAOrB,
				res.KeyFingerprint,
				protocol,
			)
			if err != nil {
				return err
			}
			ctx.p2pConfigsMutex.Lock()
			p2pConfig.PhoneCall = confirmRes.PhoneCall.(*tg.PhoneCallObj)
			ctx.p2pConfigsMutex.Unlock()
		}

		ctx.p2pConfigsMutex.RLock()
		phoneCall := p2pConfig.PhoneCall
		ctx.p2pConfigsMutex.RUnlock()

		err = ctx.binding.ConnectP2P(
			chatID,
			parseRTCServers(phoneCall.Connections),
			phoneCall.Protocol.LibraryVersions,
			phoneCall.P2PAllowed,
			"",
		)
		if err != nil {
			return err
		}

	} else {
		// Group call handling
		var err error
		jsonParams, err = ctx.binding.CreateCall(chatID)
		if err != nil {
			ctx.binding.Stop(chatID)
			return err
		}

		err = ctx.binding.SetStreamSources(chatID, ntgcalls.CaptureStream, mediaDescription)
		if err != nil {
			ctx.binding.Stop(chatID)
			return err
		}

		inputGroupCall, err := ctx.GetInputGroupCall(chatID)
		if err != nil {
			_ = ctx.binding.Stop(chatID)
			return err
		}

		if err := ctx.joinGroupCall(chatID, inputGroupCall, jsonParams, mediaDescription.Camera == nil); err != nil {
			_ = ctx.binding.Stop(chatID)
			return err
		}

		connectionMode, err := ctx.binding.GetConnectionMode(chatID)
		if err != nil {
			_ = ctx.binding.Stop(chatID)
			return err
		}

		if connectionMode == ntgcalls.StreamConnection && len(jsonParams) > 0 {
			ctx.pendingConnectionsMutex.Lock()
			ctx.pendingConnections[chatID] = &PendingConnection{
				MediaDescription: mediaDescription,
				Payload:          jsonParams,
			}
			ctx.pendingConnectionsMutex.Unlock()
		}
	}

	select {
	case err := <-waitChan:
		if err != nil {
			return err
		}
	case <-time.After(20 * time.Second):
		return fmt.Errorf("%w: no response from ntgcalls", ErrConnectionTimeout)
	}

	if conference || chatID < 0 {
		state, err := ctx.binding.GetState(chatID)
		if err != nil {
			return err
		}
		if err = ctx.joinPresentation(chatID, !state.PresentationStopped); err != nil {
			return err
		}
		return ctx.addIncomingSources(chatID)
	}
	return nil
}

func (ctx *Context) joinGroupCall(
	chatID int64,
	inputGroupCall tg.InputGroupCall,
	jsonParams string,
	videoStopped bool,
) error {
	joinAs := ctx.selfInputPeer()
	if joinAs == nil {
		return fmt.Errorf("self user unavailable")
	}

	resultParams := "{\"transport\": null}"
	callResRaw, err := ctx.app.PhoneJoinGroupCall(
		&tg.PhoneJoinGroupCallParams{
			Muted:        false,
			VideoStopped: videoStopped,
			Call:         inputGroupCall,
			Params: &tg.DataJson{
				Data: jsonParams,
			},
			JoinAs: joinAs,
		},
	)
	if err != nil {
		return err
	}

	if callRes, ok := callResRaw.(*tg.UpdatesObj); ok {
		for _, u := range callRes.Updates {
			switch update := u.(type) {
			case *tg.UpdateGroupCallConnection:
				resultParams = update.Params.Data
			case *tg.UpdateGroupCallMessage:
				ctx.callMessageReceived(chatID, update.Message)
			}
		}
	}

	return ctx.binding.Connect(chatID, resultParams, false)
}

func (ctx *Context) isReconnecting(chatID int64) bool {
	ctx.reconnectingMutex.Lock()
	defer ctx.reconnectingMutex.Unlock()
	return ctx.reconnecting[chatID]
}

func (ctx *Context) stopReconnecting(chatID int64) {
	ctx.reconnectingMutex.Lock()
	delete(ctx.reconnecting, chatID)
	ctx.reconnectingMutex.Unlock()
}

func (ctx *Context) isInGroupCall(chatID int64) bool {
	selfPeer := ctx.selfInputPeer()
	if selfPeer == nil {
		return false
	}
	groupCall, err := ctx.GetInputGroupCall(chatID)
	if err != nil {
		return false
	}
	res, err := ctx.app.PhoneGetGroupParticipants(
		groupCall,
		[]tg.InputPeer{selfPeer},
		[]int32{},
		"",
		1,
	)
	if err != nil {
		return false
	}
	return len(res.Participants) > 0 && !res.Participants[0].Left
}

func (ctx *Context) monitorReconnecting(chatID int64) {
	ctx.reconnectingMutex.Lock()
	if ctx.reconnecting[chatID] {
		ctx.reconnectingMutex.Unlock()
		return
	}
	ctx.reconnecting[chatID] = true
	ctx.reconnectingMutex.Unlock()

	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		if !ctx.isReconnecting(chatID) {
			return
		}
		if !ctx.isInGroupCall(chatID) {
			ctx.handleDisconnect(chatID)
			return
		}
	}
}

func (ctx *Context) clearCall(chatID int64) {
	ctx.stopReconnecting(chatID)
	_ = ctx.Stop(chatID)
	ctx.notifyCallDrop(chatID)
}

func (ctx *Context) handleDisconnect(chatID int64) {
	ctx.rejoiningMutex.Lock()
	if ctx.rejoining[chatID] {
		ctx.rejoiningMutex.Unlock()
		return
	}
	ctx.rejoining[chatID] = true
	ctx.rejoiningMutex.Unlock()

	defer func() {
		ctx.rejoiningMutex.Lock()
		delete(ctx.rejoining, chatID)
		ctx.rejoiningMutex.Unlock()
		ctx.stopReconnecting(chatID)
	}()

	calls, err := ctx.binding.Calls()
	if err != nil {
		return
	}
	if _, ok := calls[chatID]; !ok {
		return
	}

	if err := ctx.rejoinCall(chatID); err != nil {
		ctx.clearCall(chatID)
	}
}

func (ctx *Context) rejoinCall(chatID int64) error {
	callType, err := ctx.binding.GetCallType(chatID)
	if err != nil || callType != ntgcalls.GroupCallType {
		return fmt.Errorf("rejoin unsupported for call type: %v", err)
	}

	inputGroupCall, err := ctx.GetInputGroupCall(chatID)
	if err != nil {
		return err
	}

	ctx.presentationsMutex.Lock()
	presenting := slices.Contains(ctx.presentations, chatID)
	if presenting {
		ctx.presentations = slices.DeleteFunc(ctx.presentations, func(id int64) bool {
			return id == chatID
		})
	}
	ctx.presentationsMutex.Unlock()

	jsonParams, err := ctx.binding.Rejoin(chatID)
	if err != nil {
		return err
	}

	videoStopped := true
	if st, err := ctx.binding.GetState(chatID); err == nil {
		videoStopped = st.VideoStopped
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

	if err := ctx.joinGroupCall(chatID, inputGroupCall, jsonParams, videoStopped); err != nil {
		return err
	}

	select {
	case err := <-waitChan:
		if err != nil {
			return err
		}
	case <-time.After(20 * time.Second):
		return fmt.Errorf("%w: rejoin timeout", ErrConnectionTimeout)
	}

	ctx.callSourcesMutex.Lock()
	ctx.callSources[chatID] = &CallSources{
		Camera: make(map[int64]string),
		Screen: make(map[int64]string),
	}
	ctx.callSourcesMutex.Unlock()

	_ = ctx.addIncomingSources(chatID)

	if st, err := ctx.binding.GetState(chatID); err == nil {
		_ = ctx.setCallStatus(inputGroupCall, st)
	}
	if presenting {
		_ = ctx.joinPresentation(chatID, true)
	}
	return nil
}
