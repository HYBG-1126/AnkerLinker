package anker

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
	"time"
)

func testCoverJPEG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 240, 240))
	for row := 0; row < 240; row++ {
		for column := 0; column < 240; column++ {
			picture.SetRGBA(column, row, color.RGBA{byte(column * 7), byte(row * 11), byte(row * column), 255})
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, picture, nil); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestPrepareCover(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 480, 240))
	for row := 0; row < 240; row++ {
		for column := 0; column < 480; column++ {
			pixel := color.RGBA{R: 255, A: 255}
			if column >= 120 && column < 360 {
				pixel = color.RGBA{G: 255, A: 255}
			}
			picture.SetRGBA(column, row, pixel)
		}
	}
	var input bytes.Buffer
	if err := png.Encode(&input, picture); err != nil {
		t.Fatal(err)
	}
	encoded, err := PrepareCover(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(encoded))
	if err != nil || decoded.Bounds() != image.Rect(0, 0, 240, 240) {
		t.Fatalf("image: %v, %v", decoded, err)
	}
	red, green, _, _ := decoded.At(10, 10).RGBA()
	if green < 60000 || red > 2000 {
		t.Fatal("image was not center-cropped")
	}
	if _, err := PrepareCover([]byte("invalid")); err == nil {
		t.Fatal("invalid input accepted")
	}
}

func TestCoverTransfer(t *testing.T) {
	for _, scenario := range []string{"success", "rejected", "timeout", "bad-index", "unverified", "cancel", "disconnect"} {
		t.Run(scenario, func(t *testing.T) {
			clock := &fakeClock{}
			data := testCoverJPEG(t)
			var status CoverStatus
			var received []byte
			var pictureID uint16
			var commands []uint16
			session := &Session{phase: PhaseReady, key: InitialKey(), nonce: InitialNonce(), seen: map[string]bool{}, Schedule: clock.after,
				OnCover: func(next CoverStatus) { status = next },
			}
			reply := func(command uint16, body []byte) {
				clock.after(time.Millisecond, func() {
					sealed, err := AESGCMEncrypt(body, InitialKey(), InitialNonce(), AAD())
					if err != nil {
						t.Fatal(err)
					}
					header := []byte{3, 0, 0x0f, byte(command>>8) | 0x48, byte(command)}
					session.HandleNotification(BuildFrame(append(header, sealed...)))
				})
			}
			session.Send = func(frame []byte) {
				parsed, ok := ParseFrame(frame)
				if !ok {
					t.Fatal("invalid frame")
				}
				plain, err := AESGCMDecrypt(parsed.Body, InitialKey(), InitialNonce(), AAD())
				if err != nil {
					t.Fatal(err)
				}
				fields := tlvMap(plain)
				commands = append(commands, parsed.Command)
				switch parsed.Command {
				case cmdCoverSelect:
					if scenario == "timeout" {
						return
					}
					if len(plain) != 47 || len(fields[0xfe]) != 5 || fields[0xfe][0] != 3 {
						t.Fatalf("selection layout: %x", plain)
					}
					pictureID = uint16(binary.LittleEndian.Uint32(fields[0xa4][1:]))
					if binary.LittleEndian.Uint32(fields[0xa5][1:]) != crc32.ChecksumIEEE(data) {
						t.Fatal("wrong selection CRC")
					}
					if scenario == "rejected" {
						reply(parsed.Command, []byte{4})
						return
					}
					reply(parsed.Command, []byte{0x11})
				case cmdCoverStart:
					if len(plain) != 49 || binary.LittleEndian.Uint32(fields[0xa3][1:]) != uint32(pictureID) {
						t.Fatalf("start layout: %x", plain)
					}
					if binary.LittleEndian.Uint32(fields[0xa4][1:]) != crc32.ChecksumIEEE(data) {
						t.Fatal("wrong upload CRC")
					}
					reply(parsed.Command, []byte{0})
				case cmdCoverChunk:
					index := int(binary.LittleEndian.Uint16(fields[0xa2][1:]))
					if len(plain) != 167 || len(fields[0xa3]) != 157 || index != len(received)/156 {
						t.Fatalf("chunk layout or order: %d", index)
					}
					if _, present := fields[0xfe]; present {
						t.Fatal("chunk contains timestamp")
					}
					received = append(received, fields[0xa3][1:]...)
					last := len(received) >= len(data)
					if (index+1)%10 == 0 || last {
						next := index + 1
						if scenario == "bad-index" {
							next++
						}
						code := byte(0)
						if last {
							code = 0x10
						}
						reply(parsed.Command, append([]byte{code}, BuildTLV([]TLV{{0xa2, coverU16(next)}})...))
					}
				case CmdRealtime, CmdStatus:
					if scenario != "unverified" {
						reply(parsed.Command, append([]byte{0}, BuildTLV([]TLV{{0xe1, []byte{4, 3, 0, byte(pictureID), byte(pictureID >> 8)}}})...))
					}
				default:
					t.Fatalf("unexpected command %x", parsed.Command)
				}
			}
			if !session.StartCover(data) {
				t.Fatal("upload not started")
			}
			if session.StartCover(data) || session.SendSetting(CmdScreenBright, 50) {
				t.Fatal("concurrent write allowed")
			}
			if scenario == "cancel" || scenario == "disconnect" {
				clock.advance(400 * time.Millisecond)
				if scenario == "cancel" {
					session.CancelCover()
				} else {
					session.Stop()
				}
				count := len(commands)
				clock.advance(250 * time.Second)
				if len(commands) != count {
					t.Fatal("writes continued after cancellation")
				}
			} else {
				clock.advance(250 * time.Second)
			}
			if status.Busy || session.cover != nil {
				t.Fatal("transfer never finished")
			}
			if status.Verified != (scenario == "success") {
				t.Fatalf("status: %+v", status)
			}
			if scenario == "success" {
				if !bytes.Equal(received[:len(data)], data) {
					t.Fatal("image bytes changed")
				}
				for _, padding := range received[len(data):] {
					if padding != 0 {
						t.Fatal("nonzero padding")
					}
				}
			}
			if scenario == "bad-index" && len(received) != 1560 {
				t.Fatal("sent beyond failed checkpoint")
			}
		})
	}
}

func TestCoverRejectsInvalidInput(t *testing.T) {
	session := &Session{phase: PhaseReady}
	for _, data := range [][]byte{nil, []byte("jpeg"), make([]byte, (1<<20)+1)} {
		if session.StartCover(data) {
			t.Fatal("invalid image accepted")
		}
	}
}
