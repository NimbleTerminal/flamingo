module nimbleterminal.dev/flamingo

go 1.27.0

require (
	charm.land/bubbletea/v2 v2.4.1
	charm.land/lipgloss/v2 v2.1.1
	github.com/charmbracelet/ultraviolet v0.0.0-20261216112014-4a8c41abade1
	github.com/charmbracelet/x/ansi v0.12.1
	github.com/gogpu/gputypes v0.9.3
	github.com/gogpu/wgpu v0.35.7
	github.com/rivo/uniseg v0.4.8-0.20261110175422-3a370411ca06
	nimbleterminal.dev/booba v0.15.0
	nimbleterminal.dev/ntconsole v0.2.0
	nimbleterminal.dev/ntgpuimage v0.7.0
	nimbleterminal.dev/ntpicture v0.3.2
	nimbleterminal.dev/ntspanmap v0.0.0
)

require (
	github.com/bits-and-blooms/bitset v1.30.0 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/term v0.2.2 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/go-webgpu/goffi v0.6.9-0.20261213231421-384c00c72a45 // indirect
	github.com/go-webgpu/webgpu v0.5.5 // indirect
	github.com/gogpu/gpucontext v0.32.2 // indirect
	github.com/gogpu/naga v0.22.9 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/mattn/go-runewidth v0.0.33 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/xo/terminfo v1.3.1 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace nimbleterminal.dev/ntspanmap => ../ntspanmap

replace github.com/gogpu/wgpu => github.com/neomantra/wgpu v0.0.0-20261213223344-84bcc0aa131c

tool nimbleterminal.dev/booba/cmd/booba-assets
