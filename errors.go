package main

import "errors"

var inpErr = errors.New("ошибка ввода")
var invalidPath = errors.New("некорректный путь! проверьте существование вводимого пути!")
var emptyInput = errors.New("вы ничего не ввели")
