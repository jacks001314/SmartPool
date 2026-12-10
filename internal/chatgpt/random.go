package chatgpt

import "crypto/rand"

func randRead(value []byte) (int, error) {
	return rand.Read(value)
}
