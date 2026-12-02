package utils

import (
	// "context"
	"context"
	"fmt"
	"infinitechatgo/common/common"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var (
	minioClient *minio.Client
	minioUrl    string
)

const (
	BucketName        = "infinitechat"
	PictureExpireTime = 30000
)

// InitMinio 初始化 Minio 客户端, 在 ServiceContext 中调用
func InitMinio(rawUrl, accessKey, secretKey string) error {
	minioUrl = rawUrl

	u, err := url.Parse(rawUrl)
	if err != nil {
		// return err
		return fmt.Errorf("parse minio url error: %w", err)
	}

	userSSL := u.Scheme == "https"

	client, err := minio.New(u.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: userSSL,
	})
	if err != nil {
		return fmt.Errorf("create minio client error: %w", err)
	}
	minioClient = client
	return nil
}

// GetUploadUrl 生成预签名的上传 URL (PUT 方法)
func GetUploadUrl(bucketName string, objectName string, expires int32) string {
	presignedURL, err := minioClient.PresignedPutObject(
		context.Background(),
		bucketName,
		objectName,
		time.Duration(expires)*time.Second,
	)

	common.ThrowIfWithMsg(err != nil, common.SystemError, "获取上传 URL 失败", err)
	return presignedURL.String()
}

func GetDownLoadUrl(bucketName string, fileName string) string {
	return minioUrl + "/" + bucketName + "/" + fileName
}
