package anker

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image/jpeg"
	"time"
)

const (
	cmdCoverSelect uint16 = 0x021f
	cmdCoverStart  uint16 = 0x0220
	cmdCoverChunk  uint16 = 0x0221
	coverChunkSize        = 156
)

type CoverStatus struct {
	Busy     bool
	Sent     int
	Total    int
	Message  string
	Verified bool
	ImageKey string
}

type coverTransfer struct {
	image        []byte
	id           uint16
	hash         uint32
	next         int
	waiting      uint16
	ticket       uint64
	verifying    bool
	checks       int
	missingIndex bool
	status       CoverStatus
}

func (s *Session) StartCover(data []byte) bool {
	if !s.IsReady() || s.cover != nil || len(data) == 0 || len(data) > 1<<20 {
		return false
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 240 || config.Height != 240 {
		return false
	}
	var random [2]byte
	if _, err := rand.Read(random[:]); err != nil {
		return false
	}
	id := uint16(256) + binary.LittleEndian.Uint16(random[:])%65280
	transfer := &coverTransfer{
		image: append([]byte(nil), data...), id: id, hash: crc32.ChecksumIEEE(data),
		status: CoverStatus{Busy: true, Total: (len(data) + coverChunkSize - 1) / coverChunkSize, ImageKey: fmt.Sprintf("%x", sha256.Sum256(data))},
	}
	s.cover = transfer
	s.coverMessage("正在选择屏保图片")
	s.after(240*time.Second, func() {
		if s.cover == transfer {
			s.endCover("上传超时，已停止；设备中可能保留部分图片数据", false)
		}
	})
	s.coverRequest(cmdCoverSelect, coverEnvelope([]TLV{
		{0xa3, typedUInt8(3)},
		{0xa4, append([]byte{4}, U32LE(uint32(id))...)},
		{0xa5, append([]byte{4}, U32LE(transfer.hash)...)},
		{0xfd, append([]byte{0}, []byte("SmallChargingUrl")...)},
	}))
	return true
}

func coverEnvelope(fields []TLV) []TLV {
	result := append([]TLV{{0xa1, []byte{0x21}}}, fields...)
	return append(result, TLV{0xfe, append([]byte{3}, TimestampBytes()...)})
}

func coverU16(value int) []byte {
	return []byte{2, byte(value), byte(value >> 8)}
}

func (s *Session) coverMessage(message string) {
	if s.cover == nil {
		return
	}
	s.cover.status.Message = message
	if s.OnCover != nil {
		s.OnCover(s.cover.status)
	}
}

func (s *Session) endCover(message string, verified bool) {
	if s.cover == nil {
		return
	}
	status := s.cover.status
	status.Busy, status.Verified, status.Message = false, verified, message
	s.cover = nil
	s.logf("屏保：%s", message)
	if s.OnCover != nil {
		s.OnCover(status)
	}
}

func (s *Session) CancelCover() {
	s.endCover("上传已停止，已写入设备的图片数据不会删除", false)
}

func (s *Session) coverRequest(command uint16, fields []TLV) {
	transfer := s.cover
	if transfer == nil {
		return
	}
	transfer.waiting = command
	transfer.ticket++
	ticket := transfer.ticket
	s.after(6*time.Second, func() {
		if s.cover == transfer && transfer.ticket == ticket && transfer.waiting != 0 {
			s.endCover(fmt.Sprintf("等待 %s 响应超时，未确认屏保生效", hex4(command)), false)
		}
	})
	s.sendCommand(0x0f, command, fields)
}

func (s *Session) coverLater(delay time.Duration, action func()) {
	transfer := s.cover
	s.after(delay, func() {
		if transfer != nil && s.cover == transfer {
			action()
		}
	})
}

func (s *Session) beginCoverData() {
	transfer := s.cover
	s.coverMessage("正在准备传输")
	s.coverRequest(cmdCoverStart, coverEnvelope([]TLV{
		{0xa2, typedUInt8(1)},
		{0xa3, append([]byte{4}, U32LE(uint32(transfer.id))...)},
		{0xa4, append([]byte{4}, U32LE(transfer.hash)...)},
		{0xa5, append([]byte{3}, U32LE(uint32(len(transfer.image)))...)},
		{0xa6, typedUInt8(10)},
		{0xa7, coverU16(coverChunkSize)},
		{0xa8, coverU16(transfer.status.Total)},
	}))
}

func (s *Session) sendCoverChunk() {
	transfer := s.cover
	if transfer == nil {
		return
	}
	if transfer.next == transfer.status.Total {
		transfer.verifying = true
		s.coverMessage("传输结束，正在读取设备屏保状态")
		s.coverLater(500*time.Millisecond, s.verifyCover)
		return
	}
	index := transfer.next
	chunk := make([]byte, coverChunkSize+1)
	chunk[0] = 4
	copy(chunk[1:], transfer.image[index*coverChunkSize:min((index+1)*coverChunkSize, len(transfer.image))])
	fields := []TLV{{0xa1, []byte{0x21}}, {0xa2, coverU16(index)}, {0xa3, chunk}}
	transfer.next++
	transfer.status.Sent = transfer.next
	s.coverMessage(fmt.Sprintf("正在上传 %d / %d", transfer.next, transfer.status.Total))
	if transfer.next%10 == 0 || transfer.next == transfer.status.Total {
		s.coverRequest(cmdCoverChunk, fields)
	} else {
		s.sendCommand(0x0f, cmdCoverChunk, fields)
		s.coverLater(40*time.Millisecond, s.sendCoverChunk)
	}
}

func (s *Session) verifyCover() {
	transfer := s.cover
	transfer.checks++
	s.sendCommand(0x0f, CmdRealtime, RealtimeTLV())
	s.sendCommand(0x0f, CmdStatus, StatusTLV())
	s.coverLater(2*time.Second, func() {
		if transfer.checks >= 3 {
			s.endCover("图片已发送，但未确认设备显示；请检查充电器屏幕", false)
		} else {
			s.verifyCover()
		}
	})
}

func (s *Session) handleCover(command uint16, plain []byte) {
	transfer := s.cover
	if transfer == nil {
		return
	}
	if transfer.verifying && (command == CmdStatus || command == CmdRealtime || command == 0x0300) {
		state := tlvMap(plain)[0xe1]
		if len(state) >= 5 && state[0] == 4 && binary.LittleEndian.Uint16(state[3:5]) == transfer.id {
			message := "设备已回报所选屏保，请检查屏幕显示"
			if transfer.missingIndex {
				message += "（部分分块未返回进度索引）"
			}
			s.endCover(message, true)
		}
		return
	}
	if command != transfer.waiting || len(plain) == 0 {
		return
	}
	status := plain[0]
	if status != 0 && !(command == cmdCoverSelect && status == 0x11) &&
		!(command == cmdCoverChunk && transfer.next == transfer.status.Total && status == 0x10) {
		s.endCover(fmt.Sprintf("设备拒绝 %s：状态 0x%02X", hex4(command), status), false)
		return
	}
	transfer.waiting = 0
	transfer.ticket++
	switch command {
	case cmdCoverSelect:
		s.coverLater(150*time.Millisecond, s.beginCoverData)
	case cmdCoverStart:
		s.coverLater(200*time.Millisecond, s.sendCoverChunk)
	case cmdCoverChunk:
		fields := tlvMap(plain[1:])
		raw := fields[0xa2]
		next, known := 0, false
		if len(raw) == 2 {
			next, known = int(binary.LittleEndian.Uint16(raw)), true
		} else if value, ok := readScalar(fields, 0xa2); ok {
			next, known = int(value), true
		}
		if known && next != transfer.next {
			s.endCover("设备返回的分块进度不一致，已停止上传", false)
			return
		}
		if !known {
			transfer.missingIndex = true
		}
		s.coverLater(40*time.Millisecond, s.sendCoverChunk)
	}
}
