package main

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"unsafe"
)

// Pictures are decoded through Windows Imaging Component (WIC), which scales
// while decoding, as ImageIO does on the Mac: a JPEG decoded straight to
// 1000 pixels never builds the full 50-megapixel picture in memory, and takes a
// fraction of the time. Go's own decoders are the fallback.

var (
	clsidWICImagingFactory = mustGUID("{cacaf262-9370-4615-a13b-9f5539da4c0a}")
	iidWICImagingFactory   = mustGUID("{ec5ec8a9-c395-4314-9c77-54d7a935ff70}")
	wicPixelFormatRGBA     = mustGUID("{f5c7ad2d-6a8d-43dd-a7a8-a29935261ae9}") // 32bppRGBA (straight alpha)
)

// wicDecode decodes the first frame of path, scaled to fit within maxW×maxH
// (keeping its shape; never enlarged). maxW/maxH 0 = full size.
func wicDecode(path string, maxW, maxH int) (img *image.NRGBA, err error) {
	withCOM(COINIT_MULTITHREADED, func() {
		img, err = wicDecodeLocked(path, maxW, maxH)
	})
	return img, err
}

func wicDecodeLocked(path string, maxW, maxH int) (*image.NRGBA, error) {
	factory, err := coCreate(clsidWICImagingFactory, iidWICImagingFactory)
	if err != nil {
		return nil, err
	}
	defer factory.Release()
	const genericRead, cacheOnDemand = 0x80000000, 0
	var dec uintptr
	if hr := factory.call(3, uintptr(unsafe.Pointer(u16(path))), 0, genericRead, cacheOnDemand, uintptr(unsafe.Pointer(&dec))); int32(hr) < 0 {
		return nil, fmt.Errorf("WIC: can't open (0x%08X)", uint32(hr))
	}
	decoder := comObject(dec)
	defer decoder.Release()
	var fr uintptr
	if hr := decoder.call(13, 0, uintptr(unsafe.Pointer(&fr))); int32(hr) < 0 { // GetFrame(0)
		return nil, fmt.Errorf("WIC: no frame (0x%08X)", uint32(hr))
	}
	frame := comObject(fr)
	defer frame.Release()
	var w, h uint32
	frame.call(3, uintptr(unsafe.Pointer(&w)), uintptr(unsafe.Pointer(&h))) // GetSize
	if w == 0 || h == 0 || int64(w)*int64(h) > maxPixels {
		return nil, errors.New("WIC: no usable size")
	}
	src := frame // IWICBitmapSource
	tw, th := int(w), int(h)
	if maxW > 0 && maxH > 0 && (tw > maxW || th > maxH) {
		k := min(float64(maxW)/float64(tw), float64(maxH)/float64(th))
		tw, th = max(1, int(float64(tw)*k+0.5)), max(1, int(float64(th)*k+0.5))
		var sc uintptr
		if hr := factory.call(11, uintptr(unsafe.Pointer(&sc))); int32(hr) < 0 { // CreateBitmapScaler
			return nil, fmt.Errorf("WIC: no scaler (0x%08X)", uint32(hr))
		}
		scaler := comObject(sc)
		defer scaler.Release()
		const fant = 3 // area averaging: good for big reductions, and lets the JPEG decoder skip detail
		if hr := scaler.call(8, uintptr(src), uintptr(tw), uintptr(th), fant); int32(hr) < 0 {
			return nil, fmt.Errorf("WIC: scaling failed (0x%08X)", uint32(hr))
		}
		src = scaler
	}
	var cv uintptr
	if hr := factory.call(10, uintptr(unsafe.Pointer(&cv))); int32(hr) < 0 { // CreateFormatConverter
		return nil, fmt.Errorf("WIC: no converter (0x%08X)", uint32(hr))
	}
	conv := comObject(cv)
	defer conv.Release()
	pf := wicPixelFormatRGBA
	const ditherNone, paletteCustom = 0, 0
	if hr := conv.call(8, uintptr(src), uintptr(unsafe.Pointer(&pf)), ditherNone, 0, 0, paletteCustom); int32(hr) < 0 {
		return nil, fmt.Errorf("WIC: conversion failed (0x%08X)", uint32(hr))
	}
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	if hr := conv.call(7, 0, uintptr(out.Stride), uintptr(len(out.Pix)), uintptr(unsafe.Pointer(&out.Pix[0]))); int32(hr) < 0 { // CopyPixels
		return nil, fmt.Errorf("WIC: decoding failed (0x%08X)", uint32(hr))
	}
	return out, nil
}

// One decoded copy of the most recent pictures, so the several small copies a
// change needs (repeat fingerprint, thumbnail, Recent grid, the info box's
// blurred background) come from one decode instead of four or five.
const cachedPx = 1024

var smallCache struct {
	sync.Mutex
	order []string
	imgs  map[string]image.Image
}

func cachedSmall(path string) (image.Image, bool) {
	smallCache.Lock()
	defer smallCache.Unlock()
	img, ok := smallCache.imgs[path]
	return img, ok
}

func storeSmall(path string, img image.Image) {
	smallCache.Lock()
	defer smallCache.Unlock()
	if smallCache.imgs == nil {
		smallCache.imgs = map[string]image.Image{}
	}
	if _, ok := smallCache.imgs[path]; !ok {
		smallCache.order = append(smallCache.order, path)
	}
	smallCache.imgs[path] = img
	for len(smallCache.order) > 2 { // the current picture and the candidate being checked
		delete(smallCache.imgs, smallCache.order[0])
		smallCache.order = smallCache.order[1:]
	}
}
