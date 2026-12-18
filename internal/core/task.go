package core

type TaskType string

const (
	TaskArchitecture TaskType = "architecture"
	TaskImplement    TaskType = "implement"
	TaskTests        TaskType = "tests"
	TaskExplain      TaskType = "explain"
)

var TaskTypes = []TaskType{TaskArchitecture, TaskImplement, TaskTests, TaskExplain}
