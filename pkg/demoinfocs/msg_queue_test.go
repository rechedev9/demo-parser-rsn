package demoinfocs

import (
	"testing"

	dispatch "github.com/markus-wa/godispatch"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/proto"

	"github.com/rechedev9/demo-parser-rsn/pkg/demoinfocs/msg"
)

func newQueueTestParser(queueSize int) *parser {
	p := new(parser)
	p.msgDispatcher = new(dispatch.Dispatcher)
	p.msgDispatcher.RegisterHandler(p.handleUnreadUserCmds)
	p.initMsgQueue(queueSize)

	return p
}

func TestParser_Enqueue_KeepsOrderWhenFull(t *testing.T) {
	for _, size := range []int{0, 1, minQueueSizeToDrain} {
		p := newQueueTestParser(size)

		var got []ingameTickNumber

		p.RegisterNetMessageHandler(func(i ingameTickNumber) { got = append(got, i) })

		const n = 20 * minQueueSizeToDrain

		for i := 0; i < n; i++ {
			p.enqueue(ingameTickNumber(i))
		}

		p.msgDispatcher.SyncAllQueues()
		p.msgDispatcher.RemoveAllQueues()

		assert.Len(t, got, n)
		assert.IsIncreasing(t, got)
	}
}

func userCmdsPacket(t *testing.T, slot int32) *msg.CDemoPacket {
	t.Helper()

	data, err := proto.Marshal(&msg.CSVCMsg_UserCommands{
		Commands: []*msg.CMsgServerUserCmd{{PlayerSlot: proto.Int32(slot)}},
	})
	assert.NoError(t, err)

	var (
		out []byte
		acc uint64
		n   uint
	)

	write := func(v uint64, bits uint) {
		acc |= v << n
		for n += bits; n >= 8; n -= 8 {
			out = append(out, byte(acc))
			acc >>= 8
		}
	}

	id := uint64(msg.SVC_Messages_svc_UserCmds) //nolint:gosec
	write(id&15|16, 6)                          // 4 more bits follow
	write(id>>4, 4)
	write(uint64(len(data)), 8)

	for _, b := range data {
		write(uint64(b), 8)
	}

	write(0, 8-n%8)

	return &msg.CDemoPacket{Data: out}
}

func TestParser_UserCommands_OnlyReadForHandlers(t *testing.T) {
	p := newQueueTestParser(10)

	var slots []int32

	handler := func(m *msg.CSVCMsg_UserCommands) {
		slots = append(slots, m.GetCommands()[0].GetPlayerSlot())
	}

	p.handleDemoPacket(userCmdsPacket(t, 1))
	p.msgDispatcher.SyncAllQueues()
	assert.Empty(t, slots)

	// A message that is still queued when the handler is registered must reach it
	p.RegisterNetMessageHandler(func(string) { p.RegisterNetMessageHandler(handler) })

	block := make(chan struct{})

	p.RegisterNetMessageHandler(func(chan struct{}) { <-block })
	p.enqueue(block)
	p.enqueue("register")
	p.handleDemoPacket(userCmdsPacket(t, 2))
	close(block)
	p.msgDispatcher.SyncAllQueues()
	assert.Equal(t, []int32{2}, slots)

	p.handleDemoPacket(userCmdsPacket(t, 3))
	p.msgDispatcher.SyncAllQueues()
	assert.Equal(t, []int32{2, 3}, slots)
}
