/*
 * ● YukkiMusic
 * ○ A high-performance engine for streaming music in Telegram voicechats.
 *
 * Copyright (C) 2026 TheTeamVivek
 *
 * This program is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful, but WITHOUT ANY
 * WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
 * PARTICULAR PURPOSE. See the GNU General Public License for more details.
 *
 * Repository: https://github.com/TheTeamVivek/YukkiMusic
 */

package core

import (
	"context"
	jsonv2 "encoding/json/v2"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"yukkimusic/internal/utils"

	"yukkimusic/ntgcalls"

	state "yukkimusic/internal/core/models"
)

const (
	minSpeed         = 0.50
	maxSpeed         = 4.0
	seekEndThreshold = 10
	seekSafetyMargin = 5

	audioSampleRate = 48000
	audioChannels   = 2
	audioBitrate    = uint32(192000)

	defaultVideoWidth  = 1280
	defaultVideoHeight = 720
	defaultVideoFPS    = 30

	ffprobeTimeout = 7 * time.Second
)

// Play starts playback of a track, or queues it when something is playing.
func (r *Room) Play(t *state.Track, path string, force ...bool) error {
	forcePlay := len(force) > 0 && force[0]

	r.mu.Lock()
	if !forcePlay && r.track != nil && r.playbackWith(r.Assistant) != PlaybackIdle {
		r.queue.push(t)
		r.mu.Unlock()
		return nil
	}

	if r.track != t {
		r.loop = 0
	}
	r.track = t
	r.filePath = path
	r.offset, r.anchor = 0, time.Time{}
	r.mu.Unlock()

	touch(path)
	if err := r.play(); err != nil {
		r.mu.Lock()
		r.track = nil
		r.filePath = ""
		r.mu.Unlock()
		return err
	}

	return nil
}

// Pause pauses playback until Resume is called.
func (r *Room) Pause() error {
	ass := r.assistant()
	if ass == nil || ass.Ntg == nil {
		return ErrRoomClosed
	}

	s := r.playback()
	if s == PlaybackPaused {
		return nil
	}

	if _, err := ass.Ntg.Pause(r.ChatID); err != nil {
		return err
	}

	r.mu.Lock()
	r.offset = r.position()
	r.anchor = time.Time{}
	r.mu.Unlock()

	if s == PlaybackMuted {
		r.Unmute()
	}
	return nil
}

// Resume resumes a paused stream.
func (r *Room) Resume() error {
	ass := r.assistant()
	if ass == nil || ass.Ntg == nil {
		return ErrRoomClosed
	}

	switch r.playback() {
	case PlaybackIdle:
		return fmt.Errorf("there are no active music playing")
	case PlaybackPaused:
		if _, err := ass.Ntg.Resume(r.ChatID); err != nil {
			return err
		}

		r.mu.Lock()
		r.anchor = time.Now()
		r.mu.Unlock()
	}
	return nil
}

// Mute mutes the stream.
func (r *Room) Mute() error {
	ass := r.assistant()
	if ass == nil || ass.Ntg == nil {
		return ErrRoomClosed
	}

	s := r.playback()
	if s == PlaybackMuted {
		return nil
	}

	if _, err := ass.Ntg.Mute(r.ChatID); err != nil {
		return err
	}

	if s == PlaybackPaused {
		r.Resume()
	}
	return nil
}

// Unmute unmutes the stream.
func (r *Room) Unmute() error {
	ass := r.assistant()
	if ass == nil || ass.Ntg == nil {
		return ErrRoomClosed
	}
	_, err := ass.Ntg.Unmute(r.ChatID)
	return err
}

// Replay restarts the current track.
func (r *Room) Replay() error {
	r.mu.Lock()
	if r.track == nil || r.filePath == "" {
		r.mu.Unlock()
		return fmt.Errorf("no track to replay")
	}
	prevOffset, prevAnchor := r.offset, r.anchor
	r.offset, r.anchor = 0, time.Now()
	r.mu.Unlock()

	if err := r.play(); err != nil {
		r.mu.Lock()
		r.offset, r.anchor = prevOffset, prevAnchor
		r.mu.Unlock()
		return err
	}
	return nil
}

// Stop stops the stream and forgets the current track.
func (r *Room) Stop() error {
	r.CancelPreDownload()
	var err error
	if ass := r.assistant(); ass != nil && ass.Ntg != nil {
		err = ass.Ntg.Stop(r.ChatID)
	}

	r.mu.Lock()
	r.track = nil
	r.filePath = ""
	r.offset = 0
	r.anchor = time.Time{}
	r.mu.Unlock()

	return err
}

// Seek moves the playback position by the given number of seconds.
func (r *Room) Seek(seconds int) error {
	r.mu.Lock()
	if r.track == nil || r.filePath == "" {
		r.mu.Unlock()
		return fmt.Errorf("no track to seek")
	}

	if r.track.Duration <= 0 {
		r.mu.Unlock()
		return fmt.Errorf("cannot seek, unknown or live track duration")
	}

	pos := r.position()
	if seconds > 0 && r.track.Duration-pos <= seekEndThreshold {
		r.mu.Unlock()
		return fmt.Errorf("cannot seek, track is about to end")
	}

	newPos := pos + seconds
	if newPos >= r.track.Duration {
		newPos = r.track.Duration - seekSafetyMargin
	}
	newPos = max(newPos, 0)

	prevOffset, prevAnchor := r.offset, r.anchor
	wasMuted := r.playbackWith(r.Assistant) == PlaybackMuted
	r.offset, r.anchor = newPos, time.Now()
	r.mu.Unlock()

	if err := r.play(); err != nil {
		r.mu.Lock()
		r.offset, r.anchor = prevOffset, prevAnchor
		r.mu.Unlock()
		return err
	}

	if wasMuted {
		r.Unmute()
	}
	return nil
}

// SetSpeed changes the playback speed, keeping the current position.
func (r *Room) SetSpeed(speed float64) error {
	r.mu.Lock()
	if r.track == nil || r.filePath == "" {
		r.mu.Unlock()
		return fmt.Errorf("no track to adjust speed")
	}

	if speed < minSpeed || speed > maxSpeed {
		r.mu.Unlock()
		return fmt.Errorf(
			"invalid speed: must be between %.2fx and %.1fx",
			minSpeed,
			maxSpeed,
		)
	}

	if r.speed == speed {
		r.mu.Unlock()
		return nil
	}

	prevOffset, prevAnchor, prevSpeed := r.offset, r.anchor, r.speed
	r.offset, r.anchor, r.speed = r.position(), time.Now(), speed
	r.mu.Unlock()

	if err := r.play(); err != nil {
		r.mu.Lock()
		r.offset, r.anchor, r.speed = prevOffset, prevAnchor, prevSpeed
		r.mu.Unlock()
		return err
	}
	return nil
}

// play (re)starts the current track from its offset. It refuses rooms that
// are no longer registered, so a stale room can't rejoin the voice chat.
func (r *Room) play() error {
	if cur, ok := Rooms.Get(r.ChatID); !ok || cur != r {
		return ErrRoomClosed
	}

	r.mu.RLock()
	ass := r.Assistant
	filePath, offset, speed, isVideo := r.filePath, r.offset, r.speed, r.track != nil && r.track.Video
	r.mu.RUnlock()

	if ass == nil || ass.Ntg == nil {
		return ErrRoomClosed
	}

	desc := getMediaDescription(filePath, offset, speed, isVideo)

	if err := ass.Ntg.Play(r.ChatID, desc); err != nil {
		return err
	}

	paused := r.playback() == PlaybackPaused

	r.mu.Lock()
	r.anchor = time.Time{}
	if !paused {
		r.anchor = time.Now()
	}
	r.mu.Unlock()
	return nil
}

// Media pipeline

// getMediaDescription builds the ntgcalls media description for one track.
// Local files are probed so supported codecs can play straight from the file;
// remote streams and altered playback (seek or speed) go through ffmpeg.
func getMediaDescription(url string, pos int, speed float64, isVideo bool) ntgcalls.MediaDescription {
	p := newMediaPipeline(url, pos, speed, isVideo)

	desc := ntgcalls.MediaDescription{Microphone: p.audio()}
	if p.hasVideo() {
		desc.Camera = p.video()
	}
	return desc
}

// mediaPipeline caches everything the audio and video builders need so the
// input is probed only once per (re)start.
type mediaPipeline struct {
	url         string
	pos         int
	speed       float64
	isVideo     bool
	isRemote    bool
	baseCmd     string
	mediaInfo *ntgcalls.MediaInfo
	remote    *remoteStreamInfo
}

// newMediaPipeline clamps the speed, probes the input, and prebuilds the
// ffmpeg input prefix used by the shell-based fallbacks.
func newMediaPipeline(url string, pos int, speed float64, isVideo bool) mediaPipeline {
	speed = min(max(speed, minSpeed), maxSpeed)
	isRemote := strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")

	var mediaInfo *ntgcalls.MediaInfo
	if !isRemote {
		if info, err := ntgcalls.GetMediaInfo(url, ntgcalls.CaptureStream); err == nil {
			mediaInfo = &info
		}
	}

	var remote *remoteStreamInfo
	if mediaInfo == nil {
		remote = probeRemoteStream(url)
	}

	reconnect := ""
	if isRemote {
		reconnect = "-reconnect 1 -reconnect_streamed 1 -reconnect_delay_max 5 "
	}
	seek := ""
	if pos > 0 {
		seek = fmt.Sprintf("-ss %d ", pos)
	}

	return mediaPipeline{
		url:      url,
		pos:      pos,
		speed:    speed,
		isVideo:  isVideo,
		isRemote: isRemote,
		baseCmd: fmt.Sprintf(
			"ffmpeg %s%s-v error -i '%s' ",
			reconnect, seek, strings.ReplaceAll(url, "'", `'\''`),
		),
		mediaInfo: mediaInfo,
		remote:    remote,
	}
}

// hasVideo reports whether a camera stream should be sent. A container without
// a video stream, or a probe that found only audio, means audio-only playback.
func (p mediaPipeline) hasVideo() bool {
	if !p.isVideo {
		return false
	}
	if p.mediaInfo != nil {
		return p.mediaInfo.Video != nil
	}
	if p.remote != nil {
		return p.remote.hasVideo
	}
	return true // probe failed; still try to decode video
}

// audio returns the audio source for this track. A supported local file at
// 0:00 and 1.0x uses MediaSourceFile + FormatAuto so ntgcalls reads it
// directly; Ogg/Opus at 1.0x is remuxed; anything else is decoded to 48 kHz
// PCM, with atempo applied when speed is not 1.0x.
func (p mediaPipeline) audio() *ntgcalls.AudioDescription {
	bitrate := audioBitrate
	local := !p.isRemote && p.mediaInfo != nil &&
		p.mediaInfo.Audio != nil && p.mediaInfo.Audio.Supported

	channels := uint8(audioChannels)
	if local && p.mediaInfo.Audio.Channels == 1 {
		channels = 1
	} else if p.isRemote && p.remote != nil && p.remote.audioChannels == 1 {
		channels = 1
	}

	if p.speed == 1.0 {
		if local && p.pos == 0 {
			format := ntgcalls.FormatAuto
			return &ntgcalls.AudioDescription{
				MediaSource:  ntgcalls.MediaSourceFile,
				Input:        p.url,
				SampleRate:   audioSampleRate,
				ChannelCount: channels,
				Bitrate:      &bitrate,
				Format:       &format,
			}
		}

		passthrough := local && p.mediaInfo.Audio.Passthrough
		if p.isRemote {
			if p.remote != nil {
				passthrough = p.remote.audioCodec == "opus"
			} else {
				passthrough = hasMediaExt(p.url, ".opus", ".ogg")
			}
		}
		if passthrough {
			format := ntgcalls.FormatOgg
			return &ntgcalls.AudioDescription{
				MediaSource:  ntgcalls.MediaSourceShell,
				Input:        p.baseCmd + "-vn -sn -dn -c:a copy -f ogg pipe:1",
				SampleRate:   audioSampleRate,
				ChannelCount: channels,
				Format:       &format,
			}
		}
	}

	format := ntgcalls.FormatPCM
	var filterArg string
	if p.speed != 1.0 {
		filterArg = "-filter:a \"atempo=" + strconv.FormatFloat(p.speed, 'f', 2, 64) + "\" "
	}
	return &ntgcalls.AudioDescription{
		MediaSource: ntgcalls.MediaSourceShell,
		Input: fmt.Sprintf(
			"%s-vn -sn -dn %s-f s16le -ac %d -ar %d pipe:1",
			p.baseCmd, filterArg, channels, audioSampleRate,
		),
		SampleRate:   audioSampleRate,
		ChannelCount: channels,
		Bitrate:      &bitrate,
		Format:       &format,
	}
}

// video returns the camera source for this track. A supported local file at
// 0:00 and 1.0x uses MediaSourceFile + FormatAuto so ntgcalls reads it
// directly; 1.0x inputs that can be copied are remuxed to Matroska; anything
// else is decoded, scaled, and sent as raw I420.
func (p mediaPipeline) video() *ntgcalls.VideoDescription {
	if !p.isRemote && p.mediaInfo != nil && p.mediaInfo.Video != nil {
		v := p.mediaInfo.Video
		w, h := clampVideoDimensions(int(v.Width), int(v.Height))
		fps := clampVideoFPS(v.FrameRate)

		if p.pos == 0 && p.speed == 1.0 && v.Supported {
			format := ntgcalls.FormatAuto
			return &ntgcalls.VideoDescription{
				MediaSource: ntgcalls.MediaSourceFile,
				Input:       p.url,
				Width:       int16(w),
				Height:      int16(h),
				FPS:         uint8(fps),
				Format:      &format,
			}
		}
		if p.speed == 1.0 && v.Passthrough &&
			v.Width > 0 && v.Height > 0 &&
			int(v.Width) <= defaultVideoWidth && int(v.Height) <= defaultVideoHeight {
			return p.matroskaVideo(int(v.Width), int(v.Height), fps)
		}
		return p.rawVideo(w, h, fps, false)
	}

	fps := defaultVideoFPS
	if p.remote != nil && p.remote.fps > 0 {
		fps = p.remote.fps
	}
	if p.remote != nil && p.speed == 1.0 && p.remote.canPassthrough() {
		return p.matroskaVideo(p.remote.width, p.remote.height, fps)
	}

	var srcW, srcH int
	if p.remote != nil && p.remote.hasVideo {
		srcW, srcH = p.remote.width, p.remote.height
	}
	w, h := clampVideoDimensions(srcW, srcH)
	return p.rawVideo(w, h, fps, srcW <= 0 || srcH <= 0)
}

// matroskaVideo remuxes the input to Matroska without re-encoding.
func (p mediaPipeline) matroskaVideo(w, h, fps int) *ntgcalls.VideoDescription {
	format := ntgcalls.FormatMatroska
	return &ntgcalls.VideoDescription{
		MediaSource: ntgcalls.MediaSourceShell,
		Input:       p.baseCmd + "-an -sn -dn -c:v copy -f matroska pipe:1",
		Width:       int16(w),
		Height:      int16(h),
		FPS:         uint8(fps),
		Format:      &format,
	}
}

// rawVideo decodes and scales the input to the target raw I420 frame size.
func (p mediaPipeline) rawVideo(w, h, fps int, preserveAspect bool) *ntgcalls.VideoDescription {
	filter := fmt.Sprintf("scale=%d:%d", w, h)
	if preserveAspect {
		filter = fmt.Sprintf(
			"scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
			w, h, w, h,
		)
	}
	if p.speed != 1.0 {
		filter = fmt.Sprintf("setpts=%.4f*PTS,%s", 1.0/p.speed, filter)
	}
	format := ntgcalls.FormatI420
	return &ntgcalls.VideoDescription{
		MediaSource: ntgcalls.MediaSourceShell,
		Input: fmt.Sprintf(
			"%s-an -sn -dn -filter:v %q -f rawvideo -r %d -pix_fmt yuv420p pipe:1",
			p.baseCmd, filter, fps,
		),
		Width:  int16(w),
		Height: int16(h),
		FPS:    uint8(fps),
		Format: &format,
	}
}

// clampVideoDimensions fits w/h within the 1280x720 default and rounds both
// dimensions down to an even number, which raw I420 requires.
func clampVideoDimensions(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return defaultVideoWidth, defaultVideoHeight
	}
	if w > defaultVideoWidth {
		h = h * defaultVideoWidth / w
		w = defaultVideoWidth
	}
	if h > defaultVideoHeight {
		w = w * defaultVideoHeight / h
		h = defaultVideoHeight
	}
	w &^= 1
	h &^= 1
	if w <= 0 || h <= 0 {
		return defaultVideoWidth, defaultVideoHeight
	}
	return w, h
}

// clampVideoFPS rounds to the nearest whole frame rate and caps it at the
// default, so a probe or copy path can't ask for an unsupported FPS.
func clampVideoFPS(fps float64) int {
	if fps <= 0 {
		return defaultVideoFPS
	}
	rounded := int(fps + 0.5)
	if rounded <= 0 || rounded > defaultVideoFPS {
		return defaultVideoFPS
	}
	return rounded
}

type remoteStreamInfo struct {
	audioCodec    string
	audioChannels int
	hasVideo      bool
	codecName     string
	pixFmt        string
	width         int
	height        int
	fps           int
	hasBFrames    int
}

func (v *remoteStreamInfo) canPassthrough() bool {
	if !v.hasVideo || v.width <= 0 || v.height <= 0 ||
		v.width > defaultVideoWidth || v.height > defaultVideoHeight {
		return false
	}
	if v.pixFmt != "" && v.pixFmt != "yuv420p" && v.pixFmt != "yuvj420p" {
		return false
	}
	switch v.codecName {
	case "vp8", "vp9", "av1":
		return true
	case "h264", "hevc":
		return v.hasBFrames == 0
	default:
		return false
	}
}

type ffprobeStreamOutput struct {
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Channels     int    `json:"channels"`
		PixFmt       string `json:"pix_fmt"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		HasBFrames   int    `json:"has_b_frames"`
		AvgFrameRate string `json:"avg_frame_rate"`
		RFrameRate   string `json:"r_frame_rate"`
		Disposition  struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
}

// probeRemoteStream probes stream metadata via ffprobe for remote HTTP(S) URLs
// or local inputs that ntgcalls.GetMediaInfo could not inspect.
func probeRemoteStream(filePath string) *remoteStreamInfo {
	ctx, cancel := context.WithTimeout(context.Background(), ffprobeTimeout)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		"ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_streams",
		filePath,
	)

	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		utils.Log.Error("[probeRemoteStream] ffprobe timed out for " + filePath)
		return nil
	}
	if err != nil {
		utils.Log.Error("[probeRemoteStream] ffprobe failed for " + filePath + " : " + err.Error())
		return nil
	}

	var probe ffprobeStreamOutput
	if err := jsonv2.Unmarshal(out, &probe); err != nil {
		utils.Log.Error("[probeRemoteStream] failed to parse ffprobe JSON for " + filePath + " : " + err.Error())
		return nil
	}

	info := &remoteStreamInfo{}
	for _, s := range probe.Streams {
		switch s.CodecType {
		case "audio":
			if info.audioCodec == "" {
				info.audioCodec = strings.ToLower(s.CodecName)
				info.audioChannels = s.Channels
			}
		case "video":
			if !info.hasVideo && s.Disposition.AttachedPic == 0 && s.Width > 0 && s.Height > 0 {
				fps := parseFrameRate(s.AvgFrameRate)
				if fps <= 0 {
					fps = parseFrameRate(s.RFrameRate)
				}
				info.hasVideo = true
				info.codecName = strings.ToLower(s.CodecName)
				info.pixFmt = strings.ToLower(s.PixFmt)
				info.width = s.Width
				info.height = s.Height
				info.fps = fps
				info.hasBFrames = s.HasBFrames
			}
		}
	}

	return info
}

func parseFrameRate(rate string) int {
	numStr, denStr, ok := strings.Cut(rate, "/")
	if !ok {
		v, err := strconv.Atoi(rate)
		if err != nil || v <= 0 || v > 60 {
			return 0
		}
		return v
	}
	num, err1 := strconv.ParseFloat(numStr, 64)
	den, err2 := strconv.ParseFloat(denStr, 64)
	if err1 != nil || err2 != nil || den <= 0 || num <= 0 {
		return 0
	}
	fps := int(num/den + 0.5)
	if fps <= 0 || fps > 60 {
		return 0
	}
	return fps
}

func hasMediaExt(path string, exts ...string) bool {
	clean := path
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	clean = strings.ToLower(clean)
	for _, ext := range exts {
		if strings.HasSuffix(clean, ext) {
			return true
		}
	}
	return false
}
