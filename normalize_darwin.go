package main

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

char* normalize_nfc(const char* input) {
	CFStringRef source = CFStringCreateWithCString(kCFAllocatorDefault, input, kCFStringEncodingUTF8);
	if (source == NULL) {
		return NULL;
	}

	CFMutableStringRef mutable = CFStringCreateMutableCopy(kCFAllocatorDefault, 0, source);
	CFRelease(source);
	if (mutable == NULL) {
		return NULL;
	}

	CFStringNormalize(mutable, kCFStringNormalizationFormC);
	CFIndex length = CFStringGetLength(mutable);
	CFIndex size = CFStringGetMaximumSizeForEncoding(length, kCFStringEncodingUTF8) + 1;
	char* output = (char*)malloc(size);
	if (output == NULL) {
		CFRelease(mutable);
		return NULL;
	}

	if (!CFStringGetCString(mutable, output, size, kCFStringEncodingUTF8)) {
		CFRelease(mutable);
		free(output);
		return NULL;
	}

	CFRelease(mutable);
	return output;
}
*/
import "C"

import (
	"unsafe"
)

func normalizeToNFC(input string) (string, error) {
	cInput := C.CString(input)
	defer C.free(unsafe.Pointer(cInput))

	cOutput := C.normalize_nfc(cInput)
	if cOutput == nil {
		return "", errNormalizeFailed
	}
	defer C.free(unsafe.Pointer(cOutput))

	return C.GoString(cOutput), nil
}
