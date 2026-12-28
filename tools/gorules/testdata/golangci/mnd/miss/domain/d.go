package domain

const maxRetries = 7

func Over(n int) bool { return n > maxRetries || n == 0 || n == 1 || n == 2 }
