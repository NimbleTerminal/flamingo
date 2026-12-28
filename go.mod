module flamingo

go 1.27.0

require (
	github.com/gogpu/gputypes v0.9.3
	github.com/gogpu/wgpu v0.35.7
	nimbleterminal.dev/ntgpuimage v0.7.0
	nimbleterminal.dev/ntspanmap v0.0.0
)

require (
	github.com/go-webgpu/goffi v0.6.9-0.20261213231421-384c00c72a45 // indirect
	github.com/go-webgpu/webgpu v0.5.5 // indirect
	github.com/gogpu/gpucontext v0.32.2 // indirect
	github.com/gogpu/naga v0.22.9 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace nimbleterminal.dev/ntspanmap => ../ntspanmap

replace github.com/gogpu/wgpu => github.com/neomantra/wgpu v0.0.0-20261213223344-84bcc0aa131c
