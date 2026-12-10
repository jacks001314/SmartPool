package chatgpt

import "io"

func nopCloser(reader io.Reader) io.ReadCloser {
	return io.NopCloser(reader)
}
