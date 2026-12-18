package guest

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"

	"github.com/scuq/aditor/internal/proto"
)

// SecretCall sends one call to req.sock and returns the reply. A reply with
// an error comes back as a Go error.
func SecretCall(sock string, call proto.SecretCall) (proto.SecretReply, error) {
	c, err := net.Dial("unix", sock)
	if err != nil {
		return proto.SecretReply{}, err
	}
	defer c.Close()
	if err := json.NewEncoder(c).Encode(call); err != nil {
		return proto.SecretReply{}, err
	}
	var rep proto.SecretReply
	if err := json.NewDecoder(bufio.NewReader(c)).Decode(&rep); err != nil {
		return proto.SecretReply{}, err
	}
	if rep.Error != "" {
		return rep, errors.New(rep.Error)
	}
	return rep, nil
}
