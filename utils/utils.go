package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"csz.net/tgstate/conf"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// uploadMu serializes Telegram uploads so bursty clients (ShareX, chunked
// large-file uploads) are less likely to hit Bot API rate limits.
var uploadMu sync.Mutex

var retryAfterPattern = regexp.MustCompile(`(?i)retry after (\d+)`)

const (
	uploadMaxAttempts = 5
	uploadMaxWait     = 60 * time.Second
	uploadBaseWait    = 2 * time.Second
)

func TgFileData(fileName string, fileData io.Reader) tgbotapi.FileReader {
	return tgbotapi.FileReader{
		Name:   fileName,
		Reader: fileData,
	}
}

func UpDocument(fileData tgbotapi.FileReader) (string, error) {
	payload, err := io.ReadAll(fileData.Reader)
	if err != nil {
		return "", err
	}

	uploadMu.Lock()
	defer uploadMu.Unlock()

	bot, err := tgbotapi.NewBotAPI(conf.BotToken)
	if err != nil {
		err = sanitizeTelegramError(err)
		log.Println(err)
		return "", err
	}

	params := tgbotapi.Params{
		"chat_id": conf.ChannelName,
	}

	var lastErr error
	for attempt := 1; attempt <= uploadMaxAttempts; attempt++ {
		files := []tgbotapi.RequestFile{
			{
				Name: "document",
				Data: tgbotapi.FileReader{
					Name:   fileData.Name,
					Reader: bytes.NewReader(payload),
				},
			},
		}
		response, err := bot.UploadFiles("sendDocument", params, files)
		if err != nil {
			err = sanitizeTelegramError(err)
			lastErr = err
			wait, retryable := telegramRetryWait(err, attempt)
			if !retryable || attempt == uploadMaxAttempts {
				log.Println("上传文件到 Telegram 失败:", err)
				return "", err
			}
			log.Printf("上传文件到 Telegram 遇限流/瞬时错误，%v 后重试 (%d/%d): %v", wait, attempt, uploadMaxAttempts, err)
			time.Sleep(wait)
			continue
		}

		var msg tgbotapi.Message
		if err := json.Unmarshal([]byte(response.Result), &msg); err != nil {
			err = sanitizeTelegramError(err)
			log.Println("解析 Telegram 上传响应失败:", err)
			return "", err
		}
		var resp string
		switch {
		case msg.Document != nil:
			resp = msg.Document.FileID
		case msg.Audio != nil:
			resp = msg.Audio.FileID
		case msg.Video != nil:
			resp = msg.Video.FileID
		case msg.Sticker != nil:
			resp = msg.Sticker.FileID
		}
		if resp == "" {
			err := errors.New("telegram response does not contain file id")
			log.Println(err)
			return "", err
		}
		return resp, nil
	}
	if lastErr == nil {
		lastErr = errors.New("upload failed")
	}
	return "", lastErr
}

// telegramRetryWait reports whether an upload error should be retried and how
// long to wait. It honors Telegram's "retry after N" when present.
func telegramRetryWait(err error, attempt int) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	retryable := strings.Contains(lower, "too many requests") ||
		strings.Contains(lower, "retry after") ||
		strings.Contains(lower, "timeout") ||
		strings.Contains(lower, "temporar") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "eof")
	if !retryable {
		return 0, false
	}
	if m := retryAfterPattern.FindStringSubmatch(msg); len(m) == 2 {
		if sec, convErr := strconv.Atoi(m[1]); convErr == nil && sec > 0 {
			// honor retry-after plus a one-second cushion, capped for request lifetime
			wait := time.Duration(sec)*time.Second + time.Second
			if wait > uploadMaxWait {
				wait = uploadMaxWait
			}
			return wait, true
		}
	}
	wait := uploadBaseWait * time.Duration(1<<uint(attempt-1))
	if wait > uploadMaxWait {
		wait = uploadMaxWait
	}
	return wait, true
}

func sanitizeTelegramError(err error) error {
	if err == nil || conf.BotToken == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), conf.BotToken, "<redacted>"))
}

func GetDownloadUrl(fileID string) (string, bool) {
	bot, err := tgbotapi.NewBotAPI(conf.BotToken)
	if err != nil {
		log.Panic(err)
	}
	// 使用 getFile 方法获取文件信息
	file, err := bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
	if err != nil {
		log.Println("获取文件失败【" + fileID + "】")
		log.Println(err)
		return "", false
	}
	log.Println("获取文件成功【" + fileID + "】")
	// 获取文件下载链接
	fileURL := file.Link(conf.BotToken)
	return fileURL, true
}

func BotDo() {
	bot, err := tgbotapi.NewBotAPI(conf.BotToken)
	if err != nil {
		log.Println(sanitizeTelegramError(err))
		return
	}
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	for {
		updates, err := bot.GetUpdates(u)
		if err != nil {
			// GetUpdatesChan 会直接打印原始错误；这里显式轮询以避免日志泄露 Bot Token。
			log.Println("获取 Telegram 更新失败:", sanitizeTelegramError(err))
			time.Sleep(3 * time.Second)
			continue
		}
		for _, update := range updates {
			if update.UpdateID >= u.Offset {
				u.Offset = update.UpdateID + 1
			}
			handleUpdate(bot, update)
		}
	}
}

func handleUpdate(bot *tgbotapi.BotAPI, update tgbotapi.Update) {
	var msg *tgbotapi.Message
	if update.Message != nil {
		msg = update.Message
	}
	if update.ChannelPost != nil {
		msg = update.ChannelPost
	}
	if msg != nil && msg.Text == "get" && msg.ReplyToMessage != nil {
		var fileID string
		switch {
		case msg.ReplyToMessage.Document != nil && msg.ReplyToMessage.Document.FileID != "":
			fileID = msg.ReplyToMessage.Document.FileID
		case msg.ReplyToMessage.Video != nil && msg.ReplyToMessage.Video.FileID != "":
			fileID = msg.ReplyToMessage.Video.FileID
		case msg.ReplyToMessage.Sticker != nil && msg.ReplyToMessage.Sticker.FileID != "":
			fileID = msg.ReplyToMessage.Sticker.FileID
		}
		if fileID != "" {
			newMsg := tgbotapi.NewMessage(msg.Chat.ID, strings.TrimSuffix(conf.BaseUrl, "/")+"/d/"+fileID)
			newMsg.ReplyToMessageID = msg.MessageID
			if !strings.HasPrefix(conf.ChannelName, "@") {
				if man, err := strconv.Atoi(conf.ChannelName); err == nil && int(msg.Chat.ID) == man {
					bot.Send(newMsg)
				}
			} else {
				bot.Send(newMsg)
			}
		}
	}
}