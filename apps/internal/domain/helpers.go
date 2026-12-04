package domain

type Option[T any] struct {
	Value *T
	Set   bool
}
