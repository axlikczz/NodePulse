package checks

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// MinecraftInfo is what a Java Edition server reports in the server list.
type MinecraftInfo struct {
	Online  int    `json:"online"`
	Max     int    `json:"max"`
	Version string `json:"version"`
	MOTD    string `json:"motd"`
}

var errNotMinecraft = errors.New("no Minecraft server (Java Edition) answers at this address")

// minecraft performs a Server List Ping: https://minecraft.wiki/w/Server_List_Ping
func minecraft(ctx context.Context, target string, r *Result) error {
	host, port, err := HostPort(target)
	if err != nil {
		return err
	}
	dialHost := host
	if port == 0 {
		port = 25565
		if net.ParseIP(host) == nil {
			srvCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if _, srv, err := net.DefaultResolver.LookupSRV(srvCtx, "minecraft", "tcp", host); err == nil && len(srv) > 0 {
				dialHost, port = strings.TrimSuffix(srv[0].Target, "."), int(srv[0].Port)
			}
			cancel()
		}
	}
	start := time.Now()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(dialHost, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	var hs bytes.Buffer
	hs.WriteByte(0x00)
	writeVarInt(&hs, -1)
	writeVarInt(&hs, int32(len(host)))
	hs.WriteString(host)
	_ = binary.Write(&hs, binary.BigEndian, uint16(port))
	writeVarInt(&hs, 1)
	var out bytes.Buffer
	writeVarInt(&out, int32(hs.Len()))
	out.Write(hs.Bytes())
	out.Write([]byte{0x01, 0x00})
	if _, err := conn.Write(out.Bytes()); err != nil {
		return err
	}
	info, err := readStatus(bufio.NewReader(conn))
	if err != nil {
		return err
	}
	r.Latency = time.Since(start)
	r.Info = info
	return nil
}

func readStatus(br *bufio.Reader) (*MinecraftInfo, error) {
	size, err := readVarInt(br)
	if err != nil {
		return nil, err
	}
	if size < 3 || size > 2<<20 {
		return nil, errNotMinecraft
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(br, packet); err != nil {
		return nil, err
	}
	p := bytes.NewReader(packet)
	id, err := readVarInt(p)
	if err != nil || id != 0 {
		return nil, errNotMinecraft
	}
	n, err := readVarInt(p)
	if err != nil || n < 2 || int(n) > p.Len() {
		return nil, errNotMinecraft
	}
	body := packet[len(packet)-p.Len():][:n]
	var raw struct {
		Version     struct{ Name string }
		Players     struct{ Online, Max int }
		Description json.RawMessage
	}
	if json.Unmarshal(body, &raw) != nil {
		return nil, errNotMinecraft
	}
	return &MinecraftInfo{Online: raw.Players.Online, Max: raw.Players.Max, Version: stripFormat(raw.Version.Name), MOTD: strings.TrimSpace(stripFormat(chatText(raw.Description)))}, nil
}

// chatText flattens a chat component: a string, a list, or an object with "extra".
func chatText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var b strings.Builder
		for _, x := range list {
			b.WriteString(chatText(x))
		}
		return b.String()
	}
	var obj struct {
		Text      string
		Translate string
		Extra     []json.RawMessage
	}
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(obj.Text)
	if obj.Text == "" {
		b.WriteString(obj.Translate)
	}
	for _, x := range obj.Extra {
		b.WriteString(chatText(x))
	}
	return b.String()
}

// stripFormat removes legacy colour codes such as §a.
func stripFormat(s string) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		switch {
		case skip:
			skip = false
		case r == '§':
			skip = true
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeVarInt(b *bytes.Buffer, v int32) {
	u := uint32(v)
	for u >= 0x80 {
		b.WriteByte(byte(u) | 0x80)
		u >>= 7
	}
	b.WriteByte(byte(u))
}

func readVarInt(r io.ByteReader) (int32, error) {
	var u uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		u |= uint32(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return int32(u), nil
		}
	}
	return 0, errNotMinecraft
}
