package youplus

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/spf13/afero"
)

type FileSystemClient struct {
	client  *resty.Client
	BaseUrl string
	Auth    string
}

func NewFileSystemClient(baseUrl string, auth string) *FileSystemClient {
	return &FileSystemClient{
		client:  resty.New(),
		BaseUrl: baseUrl,
		Auth:    auth,
	}
}

func (c *FileSystemClient) authHeaders(req *resty.Request) *resty.Request {
	if c.Auth == "" {
		return req
	}
	// Prefer internal service token for File Station / host-guest splits.
	req.SetHeader("X-Internal-Token", c.Auth)
	req.SetHeader("Authorization", "Bearer "+c.Auth)
	return req
}

func fsHTTPError(op, path string, resp *resty.Response) error {
	if resp == nil || !resp.IsError() {
		return nil
	}
	body := strings.TrimSpace(string(resp.Body()))
	if body != "" {
		return fmt.Errorf("youplus fs %s %s: %s (%s)", op, path, resp.Status(), body)
	}
	return fmt.Errorf("youplus fs %s %s: %s", op, path, resp.Status())
}

func (c *FileSystemClient) Create(name string) (afero.File, error) {
	file := NewFile(c, name)
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		SetResult(&file).
		Get(c.BaseUrl + "/fs/create")
	if err != nil {
		return nil, err
	}
	if err := fsHTTPError("create", name, resp); err != nil {
		return nil, err
	}
	return file, nil
}

func (c *FileSystemClient) Mkdir(name string, perm os.FileMode) error {
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		Get(c.BaseUrl + "/fs/mkdir")
	if err != nil {
		return err
	}
	return fsHTTPError("mkdir", name, resp)
}

func (c *FileSystemClient) MkdirAll(path string, perm os.FileMode) error {
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", path).
		Get(c.BaseUrl + "/fs/mkdirall")
	if err != nil {
		return err
	}
	return fsHTTPError("mkdirall", path, resp)
}

func (c *FileSystemClient) Open(name string) (afero.File, error) {
	file := NewFile(c, name)
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		SetResult(&file).
		Get(c.BaseUrl + "/fs/open")
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("youplus fs open %s: %s", name, resp.Status())
	}
	return file, nil
}

func (c *FileSystemClient) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	file := NewFile(c, name)
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		SetResult(&file).
		Get(c.BaseUrl + "/fs/open")
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("youplus fs open %s: %s", name, resp.Status())
	}
	file.flag = flag
	return file, nil
}

func (c *FileSystemClient) Remove(name string) error {
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		Get(c.BaseUrl + "/fs/remove")
	if err != nil {
		return err
	}
	return fsHTTPError("remove", name, resp)
}

func (c *FileSystemClient) RemoveAll(path string) error {
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", path).
		Get(c.BaseUrl + "/fs/removeall")
	if err != nil {
		return err
	}
	return fsHTTPError("removeall", path, resp)
}

func (c *FileSystemClient) Rename(oldname, newname string) error {
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", newname).
		SetQueryParam("source", oldname).
		Get(c.BaseUrl + "/fs/rename")
	if err != nil {
		return err
	}
	return fsHTTPError("rename", oldname+"->"+newname, resp)
}

func (c *FileSystemClient) Stat(name string) (os.FileInfo, error) {
	file := NewFile(c, name)
	resp, err := c.authHeaders(c.client.R()).SetQueryParam("path", name).
		SetResult(&file).
		Get(c.BaseUrl + "/fs/open")
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("youplus fs stat %s: %s", name, resp.Status())
	}
	if file.Info == nil {
		return nil, os.ErrNotExist
	}
	return file.Info, nil
}

func (c *FileSystemClient) Name() string {
	return "youplus"
}

func (c *FileSystemClient) Chmod(name string, mode os.FileMode) error {
	return nil
}

func (c *FileSystemClient) Chown(name string, uid, gid int) error {
	return nil
}

func (c *FileSystemClient) Chtimes(name string, atime time.Time, mtime time.Time) error {
	return nil
}

type File struct {
	fs     *FileSystemClient
	Info   *FileInfo `json:"info"`
	path   string
	offset int64
	whence int
	flag   int
}

func NewFile(fs *FileSystemClient, path string) *File {
	return &File{
		fs:   fs,
		path: path,
	}
}
func (f *File) Close() error {
	return nil
}

func (f *File) Read(p []byte) (n int, err error) {
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("off", fmt.Sprintf("%d", f.offset)).
		SetQueryParam("whence", fmt.Sprintf("%d", f.whence)).
		Get(f.fs.BaseUrl + "/fs/file/read")
	if err != nil {
		return 0, err
	}
	content := resp.Body()
	copy(p, resp.Body())
	return len(content), io.EOF

}

func (f *File) ReadAt(p []byte, off int64) (n int, err error) {
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("off", fmt.Sprintf("%d", off)).
		SetQueryParam("whence", fmt.Sprintf("%d", f.whence)).
		Get(f.fs.BaseUrl + "/fs/file/read")
	if err != nil {
		return 0, err
	}
	content := resp.Body()
	copy(p, resp.Body())
	return len(content), io.EOF
}

func (f *File) Seek(offset int64, whence int) (int64, error) {
	f.offset = offset
	f.whence = whence
	return offset, nil
}

func (f *File) Write(p []byte) (n int, err error) {
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("off", fmt.Sprintf("%d", f.offset)).
		SetQueryParam("whence", fmt.Sprintf("%d", f.whence)).
		SetQueryParam("flag", fmt.Sprintf("%d", f.flag)).
		SetBody(p).
		Post(f.fs.BaseUrl + "/fs/file/write")
	if err != nil {
		return 0, err
	}
	if err := fsHTTPError("write", f.path, resp); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (f *File) WriteAt(p []byte, off int64) (n int, err error) {
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("off", fmt.Sprintf("%d", off)).
		SetQueryParam("whence", fmt.Sprintf("%d", f.whence)).
		SetBody(p).
		Post(f.fs.BaseUrl + "/fs/file/write")
	if err != nil {
		return 0, err
	}
	if err := fsHTTPError("write", f.path, resp); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (f *File) Name() string {
	return f.Info.FileName
}

func (f *File) Readdir(count int) ([]os.FileInfo, error) {
	var files []*FileInfo
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("count", fmt.Sprintf("%d", count)).
		SetResult(&files).
		Get(f.fs.BaseUrl + "/fs/file/readdir")
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("youplus fs readdir %s: %s", f.path, resp.Status())
	}
	result := make([]os.FileInfo, len(files))
	for i, file := range files {
		result[i] = file
	}
	return result, nil
}

func (f *File) Readdirnames(n int) ([]string, error) {
	var files []*FileInfo
	resp, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("count", fmt.Sprintf("%d", n)).
		SetResult(&files).
		Get(f.fs.BaseUrl + "/fs/file/readdir")
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("youplus fs readdir %s: %s", f.path, resp.Status())
	}
	result := make([]string, len(files))
	for i, file := range files {
		result[i] = file.Name()
	}
	return result, nil
}

func (f *File) Stat() (os.FileInfo, error) {
	return f.Info, nil
}

func (f *File) Sync() error {
	return nil
}

func (f *File) Truncate(size int64) error {
	_, err := f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("size", fmt.Sprintf("%d", size)).
		Get(f.fs.BaseUrl + "/fs/file/truncate")
	if err != nil {
		return err
	}
	return nil
}

func (f *File) WriteString(s string) (ret int, err error) {
	_, err = f.fs.authHeaders(f.fs.client.R()).SetQueryParam("path", f.path).
		SetQueryParam("off", fmt.Sprintf("%d", f.offset)).
		SetQueryParam("whence", fmt.Sprintf("%d", f.whence)).
		SetBody([]byte(s)).
		Post(f.fs.BaseUrl + "/fs/file/write")
	if err != nil {
		return 0, err
	}
	return len(s), nil
}

type FileInfo struct {
	FileName    string `json:"name"`
	FileSize    int64  `json:"size"`
	FileMode    uint32 `json:"mode"`
	FileModTime string `json:"modTime"`
	FileIsDir   bool   `json:"isDir"`
}

func (i *FileInfo) Name() string {
	return i.FileName
}

func (i *FileInfo) Size() int64 {
	return i.FileSize
}

func (i *FileInfo) Mode() fs.FileMode {
	return fs.FileMode(i.FileMode)
}

func (i *FileInfo) ModTime() time.Time {
	modTile, _ := time.Parse("2006-01-02 15:04:05", i.FileModTime)
	return modTile
}

func (i *FileInfo) IsDir() bool {
	return i.FileIsDir
}

func (i *FileInfo) Sys() interface{} {
	return nil
}
