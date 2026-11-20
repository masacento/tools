package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"gocloud.dev/blob"
	_ "gocloud.dev/blob/s3blob"
)

func UploadBlob(ctx context.Context, key string, data []byte) error {
	bucketName := os.Getenv("S3_BUCKET_NAME")
	endpoint := os.Getenv("S3_END_POINT")
	region := os.Getenv("S3_REGION")
	urlstr := fmt.Sprintf("s3://%s?region=%s&endpoint=%s", bucketName, region, endpoint)

	s3, err := NewS3Client(ctx, urlstr)
	if err != nil {
		return fmt.Errorf("create S3 client: %w", err)
	}
	defer s3.Close()

	if err := s3.PutFile(ctx, key, data); err != nil {
		return fmt.Errorf("put file to S3: %w", err)
	}

	return nil
}

// S3Client provides methods to interact with S3 buckets
type S3Client struct {
	bucket *blob.Bucket
}

// NewS3Client creates a new S3 client for the specified bucket and region
// bucketName: name of the S3 bucket
// region: AWS region (e.g., "us-west-1")
func NewS3Client(ctx context.Context, urlstr string) (*S3Client, error) {
	bucket, err := blob.OpenBucket(ctx, urlstr)
	if err != nil {
		return nil, fmt.Errorf("failed to open bucket: %w", err)
	}

	return &S3Client{bucket: bucket}, nil
}

// Close closes the bucket connection
func (c *S3Client) Close() error {
	return c.bucket.Close()
}

// FileInfo contains information about a file in the bucket
type FileInfo struct {
	Key  string
	MD5  string // ETag in S3 is the MD5 hash of the object
	Size int64
}

// ListFiles lists all files in the bucket
// prefix: optional prefix to filter files (e.g., "folder/")
// Returns a list of FileInfo objects containing file keys and ETags
func (c *S3Client) ListFiles(ctx context.Context, prefix string) ([]string, error) {
	var files []string

	iter := c.bucket.List(&blob.ListOptions{
		Prefix: prefix,
	})

	for {
		obj, err := iter.Next(ctx)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list files: %w", err)
		}
		files = append(files, obj.Key)
		fmt.Printf("File: %s, ETag: %s, Size: %d\n", obj.Key, hex.EncodeToString(obj.MD5), obj.Size)
	}

	return files, nil
}

// ListFilesWithETag lists all files in the bucket with ETag information
// prefix: optional prefix to filter files (e.g., "folder/")
// Returns a list of FileInfo objects containing file keys, ETags, and sizes
func (c *S3Client) ListFilesWithETag(ctx context.Context, prefix string) ([]FileInfo, error) {
	var files []FileInfo

	iter := c.bucket.List(&blob.ListOptions{
		Prefix: prefix,
	})

	for {
		obj, err := iter.Next(ctx)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list files: %w", err)
		}
		files = append(files, FileInfo{
			Key:  obj.Key,
			MD5:  hex.EncodeToString(obj.MD5),
			Size: obj.Size,
		})
	}

	return files, nil
}

// ListMarkdownFilesWithETag lists all markdown files in the bucket with ETag information
// prefix: optional prefix to filter files (e.g., "folder/")
// Returns a list of FileInfo objects containing file keys, ETags, and sizes for .md files only
func (c *S3Client) ListMarkdownFilesWithETag(ctx context.Context, prefix string) ([]FileInfo, error) {
	var files []FileInfo

	iter := c.bucket.List(&blob.ListOptions{
		Prefix: prefix,
	})

	for {
		obj, err := iter.Next(ctx)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list files: %w", err)
		}

		// Filter only .md files
		if len(obj.Key) >= 3 && obj.Key[len(obj.Key)-3:] == ".md" {
			files = append(files, FileInfo{
				Key:  obj.Key,
				MD5:  hex.EncodeToString(obj.MD5),
				Size: obj.Size,
			})
		}
	}

	return files, nil
}

// GetFile reads a file from the bucket
// key: the file key (path) in the bucket
// Returns the file contents as a byte slice
func (c *S3Client) GetFile(ctx context.Context, key string) ([]byte, error) {
	data, err := c.bucket.ReadAll(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", key, err)
	}
	return data, nil
}

// GetFileToPath reads a file from the bucket and saves it to a local path
// key: the file key (path) in the bucket
// localPath: the local file path to save the file
func (c *S3Client) GetFileToPath(ctx context.Context, key, localPath string) error {
	data, err := c.GetFile(ctx, key)
	if err != nil {
		return err
	}

	if err := os.WriteFile(localPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write file to %s: %w", localPath, err)
	}

	return nil
}

// PutFile uploads data to the bucket
// key: the file key (path) in the bucket
// data: the file contents as a byte slice
func (c *S3Client) PutFile(ctx context.Context, key string, data []byte) error {
	if err := c.bucket.WriteAll(ctx, key, data, nil); err != nil {
		return fmt.Errorf("failed to write file %s: %w", key, err)
	}
	return nil
}

// PutFileFromPath reads a local file and uploads it to the bucket
// key: the file key (path) in the bucket
// localPath: the local file path to read from
func (c *S3Client) PutFileFromPath(ctx context.Context, key, localPath string) error {
	data, err := os.ReadFile(localPath)
	if err != nil {
		return fmt.Errorf("failed to read local file %s: %w", localPath, err)
	}

	return c.PutFile(ctx, key, data)
}

// PutFileFromReader uploads data from an io.Reader to the bucket
// key: the file key (path) in the bucket
// reader: the io.Reader to read data from
func (c *S3Client) PutFileFromReader(ctx context.Context, key string, reader io.Reader) error {
	w, err := c.bucket.NewWriter(ctx, key, nil)
	if err != nil {
		return fmt.Errorf("failed to create writer for %s: %w", key, err)
	}

	if _, err := io.Copy(w, reader); err != nil {
		w.Close()
		return fmt.Errorf("failed to copy data to bucket: %w", err)
	}

	if err := w.Close(); err != nil {
		return fmt.Errorf("failed to close writer: %w", err)
	}

	return nil
}

// DeleteFile deletes a file from the bucket
// key: the file key (path) in the bucket
func (c *S3Client) DeleteFile(ctx context.Context, key string) error {
	if err := c.bucket.Delete(ctx, key); err != nil {
		return fmt.Errorf("failed to delete file %s: %w", key, err)
	}
	return nil
}

// Exists checks if a file exists in the bucket
// key: the file key (path) in the bucket
func (c *S3Client) Exists(ctx context.Context, key string) (bool, error) {
	exists, err := c.bucket.Exists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to check existence of %s: %w", key, err)
	}
	return exists, nil
}
