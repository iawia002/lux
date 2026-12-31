package qq

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	neturl "net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	"github.com/iawia002/lux/extractors"
	"github.com/iawia002/lux/request"
	"github.com/iawia002/lux/utils"
)

func init() {
	extractors.Register("qq", New())
}

type qqVideoInfo struct {
	Fl struct {
		Fi []struct {
			ID    int    `json:"id"`
			Name  string `json:"name"`
			Cname string `json:"cname"`
			Fs    int64  `json:"fs"`
		} `json:"fi"`
	} `json:"fl"`
	Vl struct {
		Vi []struct {
			Fn    string `json:"fn"`
			Ti    string `json:"ti"`
			Fvkey string `json:"fvkey"`
			Cl    struct {
				Fc int `json:"fc"`
				Ci []struct {
					Idx int `json:"idx"`
				} `json:"ci"`
			} `json:"cl"`
			Ul struct {
				UI []struct {
					URL string          `json:"url"`
					Hls json.RawMessage `json:"hls"`
				} `json:"ui"`
			} `json:"ul"`
		} `json:"vi"`
	} `json:"vl"`
	Msg      string `json:"msg"`
	useFvkey bool
}

type qqKeyInfo struct {
	Key string `json:"key"`
}

const (
	qqPlayerVersion     string = "3.2.19.333"
	qqPlatform          string = "11"
	qqFallbackPlatform  string = "10201"
	qqFallbackUserAgent string = "python-requests/2.31.0"
	// The web player signs getvinfo requests with a cKey. Its CDN tokens are
	// not throttled like the legacy getinfo tokens returned for some videos.
	qqModernAPI        string = "https://h5vv6.video.qq.com/getvinfo"
	qqModernAppVersion string = "3.5.57"
	qqModernPlatform   string = "10901"
	qqModernUserAgent  string = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
)

var (
	qqCkeyAESKey = []byte("Ok\xda\xa3\x9e/\x8c\xb0\x7f^r-\x9e\xde\xf3\x14")
	qqCkeyAESIV  = []byte("\x01PJ\xf3V\xe6\x19\xcf.B\xbb\xa6\x8c?p\xf9")
)

func fetchVinfo(vid, defn, refer, platform string) (qqVideoInfo, error) {
	headers := map[string]string{}
	if platform == qqFallbackPlatform {
		// The mobile API rejects the browser User-Agent used by the legacy API
		// for some videos, so use a client User-Agent for the fallback request.
		headers["User-Agent"] = qqFallbackUserAgent
	}
	html, err := request.Get(
		fmt.Sprintf(
			"http://vv.video.qq.com/getinfo?otype=json&platform=%s&defnpayver=1&appver=%s&defn=%s&vid=%s",
			platform, qqPlayerVersion, defn, vid,
		), refer, headers,
	)
	if err != nil {
		return qqVideoInfo{}, err
	}
	jsonStrings := utils.MatchOneOf(html, `QZOutputJson=(.+);$`)
	if jsonStrings == nil || len(jsonStrings) < 2 {
		return qqVideoInfo{}, errors.WithStack(extractors.ErrURLParseFailed)
	}
	jsonString := jsonStrings[1]
	var data qqVideoInfo
	if err = json.Unmarshal([]byte(jsonString), &data); err != nil {
		return qqVideoInfo{}, err
	}
	return data, nil
}

func (data qqVideoInfo) available() bool {
	return data.Msg == "" && len(data.Vl.Vi) > 0 && len(data.Fl.Fi) > 0
}

func (data qqVideoInfo) hasDirectMP4() bool {
	if len(data.Vl.Vi) == 0 {
		return false
	}
	for _, ui := range data.Vl.Vi[0].Ul.UI {
		if len(ui.Hls) == 0 || string(ui.Hls) == "null" {
			return true
		}
	}
	return false
}

func randomHex(byteLen int) (string, error) {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.WithStack(err)
	}
	return hex.EncodeToString(buf), nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func modernCKey(videoID, videoURL, guid, userAgent string, timestamp int64) string {
	payload := fmt.Sprintf(
		"%s|%d|mg3c3b04ba|%s|%s|%s|%s|%s||Mozilla|Netscape|Windows x86_64|00|",
		videoID, timestamp, qqModernAppVersion, guid, qqModernPlatform,
		truncateRunes(videoURL, 48), truncateRunes(strings.ToLower(userAgent), 48),
	)
	checksum := 0
	for _, char := range payload {
		checksum += int(char)
	}
	raw := []byte(fmt.Sprintf("|%d|%s", checksum, payload))
	if remainder := len(raw) % aes.BlockSize; remainder != 0 {
		raw = append(raw, bytes.Repeat([]byte(" "), aes.BlockSize-remainder)...)
	}
	block, err := aes.NewCipher(qqCkeyAESKey)
	if err != nil {
		return ""
	}
	cipher.NewCBCEncrypter(block, qqCkeyAESIV).CryptBlocks(raw, raw)
	return strings.ToUpper(hex.EncodeToString(raw))
}

func fetchModernVinfo(vid, defn, videoURL string) (qqVideoInfo, error) {
	guid, err := randomHex(8)
	if err != nil {
		return qqVideoInfo{}, err
	}
	flowID, err := randomHex(16)
	if err != nil {
		return qqVideoInfo{}, err
	}
	cid := ""
	if matches := utils.MatchOneOf(videoURL, `/x/cover/(\w+)/`); len(matches) > 1 {
		cid = matches[1]
	}
	values := neturl.Values{}
	values.Set("vid", vid)
	values.Set("cid", cid)
	values.Set("cKey", modernCKey(vid, videoURL, guid, qqModernUserAgent, time.Now().Unix()))
	values.Set("encryptVer", "8.1")
	values.Set("spcaptiontype", "0")
	values.Set("sphls", "0")
	values.Set("dtype", "0")
	values.Set("defn", defn)
	values.Set("spsrt", "2")
	values.Set("sphttps", "1")
	values.Set("otype", "json")
	values.Set("spwm", "1")
	values.Set("hevclv", "28")
	values.Set("drm", "40")
	values.Set("spvideo", "4")
	values.Set("spsfrhdr", "100")
	values.Set("host", "v.qq.com")
	values.Set("referer", "v.qq.com")
	values.Set("ehost", videoURL)
	values.Set("appVer", qqModernAppVersion)
	values.Set("platform", qqModernPlatform)
	values.Set("guid", guid)
	values.Set("flowid", flowID)

	html, err := request.Get(
		qqModernAPI+"?"+values.Encode(),
		videoURL,
		map[string]string{"User-Agent": qqModernUserAgent},
	)
	if err != nil {
		return qqVideoInfo{}, err
	}
	jsonStrings := utils.MatchOneOf(html, `QZOutputJson=(.+);$`)
	if jsonStrings == nil || len(jsonStrings) < 2 {
		return qqVideoInfo{}, errors.WithStack(extractors.ErrURLParseFailed)
	}
	var data qqVideoInfo
	if err = json.Unmarshal([]byte(jsonStrings[1]), &data); err != nil {
		return qqVideoInfo{}, err
	}
	return data, nil
}

func getVinfo(vid, defn, refer, videoURL string) (qqVideoInfo, error) {
	data, err := fetchVinfo(vid, defn, refer, qqPlatform)
	if err != nil {
		return qqVideoInfo{}, err
	}
	if data.available() {
		return data, nil
	}

	modern, modernErr := fetchModernVinfo(vid, defn, videoURL)
	if modernErr == nil && modern.available() && modern.hasDirectMP4() &&
		len(modern.Fl.Fi) == 1 && modern.Vl.Vi[0].Cl.Fc <= 1 {
		modern.useFvkey = true
		return modern, nil
	}

	fallback, fallbackErr := fetchVinfo(vid, defn, refer, qqFallbackPlatform)
	if fallbackErr == nil && fallback.available() {
		return fallback, nil
	}
	if fallbackErr != nil {
		if data.Msg == "" {
			return qqVideoInfo{}, fallbackErr
		}
	} else if fallback.Msg != "" {
		return qqVideoInfo{}, errors.WithStack(errors.New(fallback.Msg))
	}
	if data.Msg != "" {
		return qqVideoInfo{}, errors.WithStack(errors.New(data.Msg))
	}
	return qqVideoInfo{}, errors.WithStack(extractors.ErrURLParseFailed)
}

func genStreams(vid, cdn, videoURL string, data qqVideoInfo) (map[string]*extractors.Stream, error) {
	streams := make(map[string]*extractors.Stream)
	var vkey string
	// number of fragments
	var clips int

	for _, fi := range data.Fl.Fi {
		var fmtIDPrefix string
		var fns []string
		formatData := data
		if slices.Contains([]string{"shd", "fhd"}, fi.Name) {
			fnParts := strings.Split(data.Vl.Vi[0].Fn, ".")
			if len(fnParts) >= 2 && utils.MatchOneOf(fnParts[1], `^p(\d{3})$`) != nil {
				fmtIDPrefix = "p"
				fmtIDName := fmt.Sprintf("%s%d", fmtIDPrefix, fi.ID%10000)
				fns = []string{fnParts[0], fmtIDName, "mp4"}
			} else {
				// Some mobile API responses already contain the final filename,
				// for example "video.f632.mp4", so use it as-is.
				fns = fnParts
			}
			clips = data.Vl.Vi[0].Cl.Fc
			if clips == 0 {
				clips = 1
			}
		} else {
			tmpData, err := getVinfo(vid, fi.Name, cdn, videoURL)
			if err != nil {
				return nil, errors.WithStack(err)
			}
			formatData = tmpData
			fns = strings.Split(tmpData.Vl.Vi[0].Fn, ".")
			if len(fns) >= 3 && utils.MatchOneOf(fns[1], `^p(\d{3})$`) != nil {
				fmtIDPrefix = "p"
			}
			clips = tmpData.Vl.Vi[0].Cl.Fc
			if clips == 0 {
				clips = 1
			}
		}

		var urls []*extractors.Part
		var totalSize int64
		var filename string
		for part := 1; part < clips+1; part++ {
			// Multiple fragments per streams
			if fmtIDPrefix == "p" {
				if len(fns) < 4 {
					// If the number of fragments > 0, the filename needs to add the number of fragments
					// n0687peq62x.p709.mp4 -> n0687peq62x.p709.1.mp4
					fns = append(fns[:2], append([]string{strconv.Itoa(part)}, fns[2:]...)...)
				} else {
					fns[2] = strconv.Itoa(part)
				}
			}
			filename = strings.Join(fns, ".")
			if !formatData.useFvkey {
				html, err := request.Get(
					fmt.Sprintf(
						"http://vv.video.qq.com/getkey?otype=json&platform=11&appver=%s&filename=%s&format=%d&vid=%s",
						qqPlayerVersion, filename, fi.ID, vid,
					), "", nil,
				)
				if err != nil {
					return nil, errors.WithStack(err)
				}
				jsonStrings := utils.MatchOneOf(html, `QZOutputJson=(.+);$`)
				if jsonStrings == nil || len(jsonStrings) < 2 {
					return nil, errors.WithStack(extractors.ErrURLParseFailed)
				}

				var keyData qqKeyInfo
				if err = json.Unmarshal([]byte(jsonStrings[1]), &keyData); err != nil {
					return nil, errors.WithStack(err)
				}
				vkey = keyData.Key
			}
			if vkey == "" {
				vkey = formatData.Vl.Vi[0].Fvkey
			}
			realURL := fmt.Sprintf("%s%s?vkey=%s", cdn, filename, vkey)
			size, err := request.Size(realURL, cdn)
			if err != nil {
				return nil, errors.WithStack(err)
			}
			urlData := &extractors.Part{
				URL:  realURL,
				Size: size,
				Ext:  "mp4",
			}
			urls = append(urls, urlData)
			totalSize += size
		}
		streams[fi.Name] = &extractors.Stream{
			Parts:   urls,
			Size:    totalSize,
			Quality: fi.Cname,
		}
	}
	return streams, nil
}

type extractor struct{}

// New returns a qq extractor.
func New() extractors.Extractor {
	return &extractor{}
}

// Extract is the main function to extract the data.
func (e *extractor) Extract(url string, option extractors.Options) ([]*extractors.Data, error) {
	vids := utils.MatchOneOf(url, `vid=(\w+)`, `/(\w+)\.html`)
	if vids == nil || len(vids) < 2 {
		return nil, errors.WithStack(extractors.ErrURLParseFailed)
	}
	vid := vids[1]

	if len(vid) != 11 {
		u, err := request.Get(url, url, nil)
		if err != nil {
			return nil, errors.WithStack(err)
		}

		vids = utils.MatchOneOf(
			u, `vid=(\w+)`, `vid:\s*["'](\w+)`, `vid\s*=\s*["']\s*(\w+)`,
		)
		if vids == nil || len(vids) < 2 {
			return nil, errors.WithStack(extractors.ErrURLParseFailed)
		}
		vid = vids[1]
	}

	data, err := getVinfo(vid, "shd", url, url)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	cdn := data.Vl.Vi[0].Ul.UI[0].URL
	streams, err := genStreams(vid, cdn, url, data)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	return []*extractors.Data{
		{
			Site:    "腾讯视频 v.qq.com",
			Title:   data.Vl.Vi[0].Ti,
			Type:    extractors.DataTypeVideo,
			Streams: streams,
			URL:     url,
		},
	}, nil
}
