//go:build !shake

package main

func jitter(n uint32) uint32 { return n }

func startLoad() {}
