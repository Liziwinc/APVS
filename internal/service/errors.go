package service

import "errors"

var (
	// ErrNoFiles indicates that an upload contained no files.
	ErrNoFiles = errors.New("no files in batch")
	// ErrTooManyFiles indicates that an upload exceeds the batch file limit.
	ErrTooManyFiles = errors.New("too many files in batch")
	// ErrUnsupportedImage indicates that a file is not a supported image.
	ErrUnsupportedImage = errors.New("unsupported image format")
	// ErrFileTooLarge indicates that a file exceeds the upload limit.
	ErrFileTooLarge = errors.New("file too large")
	// ErrBatchTooLarge indicates that the whole upload exceeds the batch limit.
	ErrBatchTooLarge = errors.New("batch too large")
	// ErrFilterOrder indicates that files were sent before the filter field.
	ErrFilterOrder = errors.New("filter must be sent before files")
	// ErrInvalidUpload indicates a malformed multipart request.
	ErrInvalidUpload = errors.New("invalid upload")
	// ErrPublishFailed indicates that at least one task was not queued.
	ErrPublishFailed = errors.New("publish failed")
	// ErrInvalidImageType indicates an unsupported image kind in a URL.
	ErrInvalidImageType = errors.New("invalid image type")
	// ErrImageNotFound indicates that an image file is missing on disk.
	ErrImageNotFound = errors.New("image not found")
)
