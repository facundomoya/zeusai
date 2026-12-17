package core

type TaskType string

const (
	TaskArchitecture TaskType = "architecture"
	TaskDebug        TaskType = "debug"
	TaskRefactor     TaskType = "refactor"
	TaskFeature      TaskType = "feature"
	TaskTests        TaskType = "tests"
	TaskDocs         TaskType = "docs"
	TaskCommit       TaskType = "commit"
	TaskExplain      TaskType = "explain"
	TaskSmall        TaskType = "small"
)

var TaskTypes = []TaskType{
	TaskArchitecture, TaskDebug, TaskRefactor, TaskFeature, TaskTests, TaskDocs, TaskCommit, TaskExplain, TaskSmall,
}
