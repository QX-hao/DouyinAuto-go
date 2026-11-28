package douyin

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

const maxImageSize = 50 << 20

func (u *resourceUploader) uploadImage(ctx context.Context, data []byte, comment bool) (ImageInfo, error) {
	if len(data) == 0 {
		return ImageInfo{}, newError(ErrInvalidParameter, "image data is empty", nil)
	}
	if len(data) > maxImageSize {
		return ImageInfo{}, newError(ErrFileTooLarge, "image exceeds 50 MB", nil)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ImageInfo{}, newError(ErrFileFormatUnsupported, "unsupported or invalid image format", err)
	}
	info, err := u.uploadWithAuth(ctx, data, comment)
	if err != nil {
		return ImageInfo{}, err
	}
	info.Width = config.Width
	info.Height = config.Height
	if info.MD5 == "" {
		sum := md5.Sum(data)
		info.MD5 = hex.EncodeToString(sum[:])
	}
	if info.FileSize == 0 {
		info.FileSize = len(data)
	}
	return info, nil
}

func (u *resourceUploader) uploadImageFile(ctx context.Context, path string, comment bool) (ImageInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ImageInfo{}, newError(ErrFileNotFound, "image file not found: "+path, err)
		}
		return ImageInfo{}, newError(ErrFileNotFound, "read image file: "+path, err)
	}
	if len(data) == 0 {
		return ImageInfo{}, newError(ErrInvalidParameter, "image file is empty", nil)
	}
	return u.uploadImage(ctx, data, comment)
}

func validateImageData(data []byte) error {
	if len(data) == 0 {
		return newError(ErrInvalidParameter, "image data is empty", nil)
	}
	if len(data) > maxImageSize {
		return newError(ErrFileTooLarge, fmt.Sprintf("image exceeds %d bytes", maxImageSize), nil)
	}
	return nil
}
