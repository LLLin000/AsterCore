module github.com/LLLin000/AsterCore/vizui

go 1.27.3

require (
	github.com/LLLin000/AsterCore v0.0.0-20261214154842-325b4f944093
	github.com/LLLin000/AsterUI v0.0.0-20261213101500-1876b44685bb
	github.com/egoist/mygo v1.0.0-beta.14
)

require (
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace (
	github.com/LLLin000/AsterCore => ..
	github.com/LLLin000/AsterUI => ../../AsterUI
)
