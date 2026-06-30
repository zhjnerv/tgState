package control

import (
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"csz.net/tgstate/assets"
	"csz.net/tgstate/conf"
	"csz.net/tgstate/utils"
)

type documentUploader func(fileName string, fileData io.Reader) (string, error)

var uploadDocument documentUploader = func(fileName string, fileData io.Reader) (string, error) {
	return utils.UpDocument(utils.TgFileData(fileName, fileData))
}

// UploadImageAPI 上传图片api
func UploadImageAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodPost {
		// 获取上传的文件
		file, header, err := r.FormFile("image")
		if err != nil {
			errJsonMsg("Unable to get file", w)
			// http.Error(w, "Unable to get file", http.StatusBadRequest)
			return
		}
		defer file.Close()
		if conf.Mode != "p" && r.ContentLength > 20*1024*1024 {
			// 检查文件大小
			errJsonMsg("File size exceeds 20MB limit", w)
			return
		}
		// 检查文件类型
		allowedExts := []string{".jpg", ".jpeg", ".png"}
		ext := filepath.Ext(header.Filename)
		valid := false
		for _, allowedExt := range allowedExts {
			if ext == allowedExt {
				valid = true
				break
			}
		}
		if conf.Mode != "p" && !valid {
			errJsonMsg("Invalid file type. Only .jpg, .jpeg, and .png are allowed.", w)
			// http.Error(w, "Invalid file type. Only .jpg, .jpeg, and .png are allowed.", http.StatusBadRequest)
			return
		}
		fileID, err := uploadDocument(header.Filename, file)
		if err != nil || fileID == "" {
			log.Println("上传文件失败:", err)
			errJsonMsg("Upload failed", w)
			return
		}
		writeSuccessResponse(fileID, w)
		return
	}

	// 如果不是POST请求，返回错误响应
	http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
}

// UploadChunkAPI 将客户端分片作为普通 Telegram document 上传，并返回该分片的 FileID。
func UploadChunkAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}
	log.Println("API分片上传开始，ContentLength:", r.ContentLength)
	file, header, err := r.FormFile("image")
	if err != nil {
		log.Println("API分片上传缺少文件:", err)
		errJsonMsg("Unable to get file", w)
		return
	}
	defer file.Close()
	fileName := "chunk"
	if header != nil && header.Filename != "" {
		fileName = header.Filename
	}
	fileID, err := uploadDocument(fileName, file)
	if err != nil || fileID == "" {
		log.Println("API分片上传失败:", err)
		errJsonMsg("Upload failed", w)
		return
	}
	log.Println("API分片上传成功:", fileID)
	writeSuccessResponse(fileID, w)
}

type completeUploadRequest struct {
	Filename string   `json:"filename"`
	Size     int64    `json:"size"`
	Chunks   []string `json:"chunks"`
}

// UploadCompleteAPI 根据客户端提交的分片 FileID 生成 tgstate-blob 索引文件。
func UploadCompleteAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}
	var req completeUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Println("API分片合并请求解析失败:", err)
		errJsonMsg("Invalid request body", w)
		return
	}
	manifest, err := buildBlobManifest(req.Filename, req.Size, req.Chunks)
	if err != nil {
		log.Println("API分片合并参数非法:", err)
		errJsonMsg(err.Error(), w)
		return
	}
	log.Println("API分片合并开始，filename:", req.Filename, "size:", req.Size, "chunks:", len(req.Chunks))
	fileID, err := uploadDocument(manifestFileName(req.Filename), strings.NewReader(manifest))
	if err != nil || fileID == "" {
		log.Println("API分片索引上传失败:", err)
		errJsonMsg("Upload manifest failed", w)
		return
	}
	log.Println("API分片合并成功:", fileID)
	writeSuccessResponse(fileID, w)
}

func writeSuccessResponse(fileID string, w http.ResponseWriter) {
	path := conf.FileRoute + fileID
	res := conf.UploadResponse{
		Code:    1,
		Message: path,
		ImgUrl:  strings.TrimSuffix(conf.BaseUrl, "/") + path,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(res)
}

func errJsonMsg(msg string, w http.ResponseWriter) {
	// 这里示例直接返回JSON响应
	response := conf.UploadResponse{
		Code:    0,
		Message: msg,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func buildBlobManifest(filename string, size int64, chunks []string) (string, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return "", errors.New("filename is required")
	}
	if strings.ContainsAny(filename, "\r\n") {
		return "", errors.New("filename is invalid")
	}
	if size <= 0 {
		return "", errors.New("size is invalid")
	}
	if len(chunks) == 0 {
		return "", errors.New("chunks is required")
	}
	lines := []string{"tgstate-blob", filename, "size" + strconv.FormatInt(size, 10)}
	for _, chunk := range chunks {
		fileID := cleanFileID(chunk)
		if fileID == "" {
			return "", errors.New("chunk fileID is invalid")
		}
		lines = append(lines, fileID)
	}
	return strings.Join(lines, "\n"), nil
}

func cleanFileID(fileID string) string {
	fileID = strings.TrimSpace(fileID)
	fileID = strings.TrimPrefix(fileID, conf.FileRoute)
	return strings.TrimSpace(fileID)
}

func manifestFileName(filename string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "fileAll.txt"
	}
	return name + ".tgstate.txt"
}

func D(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	id := strings.TrimPrefix(path, conf.FileRoute)
	if id == "" {
		// 设置响应的状态码为 404
		w.WriteHeader(http.StatusNotFound)
		// 写入响应内容
		w.Write([]byte("404 Not Found"))
		return
	}

	// 发起HTTP GET请求来获取Telegram图片
	fileUrl, _ := utils.GetDownloadUrl(id)
	resp, err := http.Get(fileUrl)
	if err != nil {
		http.Error(w, "Failed to fetch content", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Disposition", "inline") // 设置为 "inline" 以支持在线播放
	// 检查Content-Type是否为图片类型
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/octet-stream") {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("404 Not Found"))
		return
	}
	contentLength, err := strconv.Atoi(resp.Header.Get("Content-Length"))
	if err != nil {
		log.Println("获取Content-Length出错:", err)
		return
	}
	buffer := make([]byte, contentLength)
	n, err := resp.Body.Read(buffer)
	defer resp.Body.Close()
	if err != nil && err != io.ErrUnexpectedEOF {
		log.Println("读取响应主体数据时发生错误:", err)
		return
	}
	// 输出文件内容到控制台
	if string(buffer[:12]) == "tgstate-blob" {
		content := string(buffer)
		lines := strings.Split(content, "\n")
		log.Println("分块文件:" + lines[1])
		var fileSize string
		var startLine = 2
		if strings.HasPrefix(lines[2], "size") {
			fileSize = lines[2][len("size"):]
			startLine = startLine + 1
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+lines[1]+"\"")
		w.Header().Set("Content-Length", fileSize)
		for i := startLine; i < len(lines); i++ {
			fileStatus := false
			var fileUrl string
			var reTry = 0
			for !fileStatus {
				if reTry > 0 {
					time.Sleep(5 * time.Second)
				}
				reTry = reTry + 1
				fileUrl, fileStatus = utils.GetDownloadUrl(strings.ReplaceAll(lines[i], " ", ""))
			}
			blobResp, err := http.Get(fileUrl)
			if err != nil {
				http.Error(w, "Failed to fetch content", http.StatusInternalServerError)
				return
			}
			_, err = io.Copy(w, blobResp.Body)
			blobResp.Body.Close()
			if err != nil {
				log.Println("写入响应主体数据时发生错误:", err)
				return
			}
		}
	} else {
		// 使用DetectContentType函数检测文件类型
		w.Header().Set("Content-Type", http.DetectContentType(buffer))
		_, err = w.Write(buffer[:n])
		if err != nil {
			http.Error(w, "Failed to write content", http.StatusInternalServerError)
			log.Println(http.StatusInternalServerError)
			return
		}
		_, err = io.Copy(w, resp.Body)
		resp.Body.Close()
		if err != nil {
			log.Println(http.StatusInternalServerError)
			return
		}
	}
}

// Index 首页
func Index(w http.ResponseWriter, r *http.Request) {
	htmlPath := "templates/images.tmpl"
	if conf.Mode == "p" {
		htmlPath = "templates/files.tmpl"
	}
	file, err := assets.Templates.ReadFile(htmlPath)
	if err != nil {
		http.Error(w, "HTML file not found", http.StatusNotFound)
		return
	}
	// 读取头部模板
	headerFile, err := assets.Templates.ReadFile("templates/header.tmpl")
	if err != nil {
		http.Error(w, "Header template not found", http.StatusNotFound)
		return
	}

	// 读取页脚模板
	footerFile, err := assets.Templates.ReadFile("templates/footer.tmpl")
	if err != nil {
		http.Error(w, "Footer template not found", http.StatusNotFound)
		return
	}

	// 创建HTML模板并包括头部
	tmpl := template.New("html")
	tmpl, err = tmpl.Parse(string(headerFile))
	if err != nil {
		http.Error(w, "Error parsing header template", http.StatusInternalServerError)
		return
	}

	// 包括主HTML内容
	tmpl, err = tmpl.Parse(string(file))
	if err != nil {
		http.Error(w, "Error parsing HTML template", http.StatusInternalServerError)
		return
	}

	// 包括页脚
	tmpl, err = tmpl.Parse(string(footerFile))
	if err != nil {
		http.Error(w, "Error parsing footer template", http.StatusInternalServerError)
		return
	}

	// 直接将HTML内容发送给客户端
	w.Header().Set("Content-Type", "text/html")
	err = tmpl.Execute(w, nil)
	if err != nil {
		http.Error(w, "Error rendering HTML template", http.StatusInternalServerError)
	}
}

func Pwd(w http.ResponseWriter, r *http.Request) {
	// 输出 HTML 表单
	if r.Method != http.MethodPost {
		file, err := assets.Templates.ReadFile("templates/pwd.tmpl")
		if err != nil {
			http.Error(w, "HTML file not found", http.StatusNotFound)
			return
		}
		// 读取头部模板
		headerFile, err := assets.Templates.ReadFile("templates/header.tmpl")
		if err != nil {
			http.Error(w, "Header template not found", http.StatusNotFound)
			return
		}

		// 创建HTML模板并包括头部
		tmpl := template.New("html")
		if tmpl, err = tmpl.Parse(string(headerFile)); err != nil {
			http.Error(w, "Error parsing Header template", http.StatusInternalServerError)
			return
		}

		// 包括主HTML内容
		if tmpl, err = tmpl.Parse(string(file)); err != nil {
			http.Error(w, "Error parsing File template", http.StatusInternalServerError)
			return
		}

		// 直接将HTML内容发送给客户端
		w.Header().Set("Content-Type", "text/html")
		if err := tmpl.Execute(w, nil); err != nil {
			http.Error(w, "Error rendering HTML template", http.StatusInternalServerError)
		}
		return
	}
	// 设置cookie
	cookie := http.Cookie{
		Name:  "p",
		Value: r.FormValue("p"),
	}
	http.SetCookie(w, &cookie)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 只有当密码设置并且不为"none"时，才进行检查
		if conf.Pass != "" && conf.Pass != "none" {
			if isAPIPath(r.URL.Path) {
				pass := r.URL.Query().Get("pass")
				if pass != "" {
					if pass == conf.Pass {
						next(w, r)
						return
					}
					errJsonMsg("Invalid password", w)
					return
				}
				if !hasValidPasswordCookie(r) {
					errJsonMsg("Invalid password", w)
					return
				}
				next(w, r)
				return
			}
			if !hasValidPasswordCookie(r) {
				http.Redirect(w, r, "/pwd", http.StatusSeeOther)
				return
			}
		}
		next(w, r)
	}
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func hasValidPasswordCookie(r *http.Request) bool {
	cookie, err := r.Cookie("p")
	return err == nil && cookie.Value == conf.Pass
}
