module leafen.org/leafen/leafen-drive

go 1.27.5

replace github.com/reearth/ygo => ../third_party/ygo

replace github.com/benbjohnson/litestream => ../third_party/litestream

require (
	ganigeorgiev.com/pocketbase/dbx v1.13.0
	golang.org/x/image v0.48.0
	golang.org/x/sync v0.25.0
	golang.org/x/text v0.44.0
	// Leafen, which this is built inside: its folder is the one this lies in.
	leafen.org/leafen v0.0.0
	modernc.org/sqlite v1.62.0
)

require (
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/ikawaha/kagome-dict v1.1.7 // indirect
	github.com/ikawaha/kagome-dict-ko v0.2.4 // indirect
	github.com/ikawaha/kagome/v2 v2.11.1 // indirect
	github.com/jolestar/go-commons-pool/v2 v2.1.2 // indirect
	github.com/klauspost/compress v1.20.4 // indirect
	github.com/klippa-app/go-pdfium v1.21.6 // indirect
	github.com/kljensen/snowball v0.10.0 // indirect
	github.com/ledongthuc/pdf v0.0.0-20261125152515-e8918f005efa // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/tetratelabs/wazero v1.12.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/pion/webrtc/v4 => github.com/livekit/webrtc-pion/v4 v4.2.25-warp.5

replace github.com/pion/ice/v4 => github.com/livekit/ice/v4 v4.4.8-warp.5

replace (
	leafen.org/leafen => ../
	leafen.org/leafen/leafen-messenger => ../leafen-messenger
	leafen.org/leafen/leafen-office => ../leafen-office
)
