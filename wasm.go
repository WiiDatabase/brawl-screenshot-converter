//go:build js && wasm

package main

import "syscall/js"

func main() {
	js.Global().Set("convertBrawlScreenshot", js.FuncOf(convertJS))
	select {}
}

func convertJS(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return map[string]any{"error": "expected one Uint8Array argument"}
	}
	src := args[0]
	data := make([]byte, src.Get("length").Int())
	js.CopyBytesToGo(data, src)

	out, err := convertBytes(data)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}

	dst := js.Global().Get("Uint8Array").New(len(out.JPEG))
	js.CopyBytesToJS(dst, out.JPEG)
	return map[string]any{"jpeg": dst, "ratio": out.Ratio}
}
