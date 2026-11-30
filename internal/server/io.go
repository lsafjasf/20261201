package server

import (
	"errors"
	"io"
)

const maxUploadBytes = 4 << 20

func readLimited(file io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxUploadBytes {
		return nil, errors.New("file exceeds 4 MiB limit")
	}
	return data, nil
}
