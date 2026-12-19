package core

type TaskType string

const (
	TaskUnderstand TaskType = "understand"
	TaskBuild      TaskType = "build"
	TaskVerify     TaskType = "verify"
	TaskClose      TaskType = "close"
)

var TaskTypes = []TaskType{TaskUnderstand, TaskBuild, TaskVerify, TaskClose}
