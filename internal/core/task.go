package core

// TaskType is the kind of work a prompt asks for; the router rates models per type.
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

	TaskDataAnalysis TaskType = "data_analysis"
	TaskSQL          TaskType = "sql"
	TaskDataPipeline TaskType = "data_pipeline"
	TaskML           TaskType = "ml"
)

// TaskTypes lists every task type, in the order the setup screen shows them.
var TaskTypes = []TaskType{
	TaskArchitecture, TaskDebug, TaskRefactor, TaskFeature, TaskTests, TaskDocs, TaskCommit, TaskExplain, TaskSmall,
	TaskDataAnalysis, TaskSQL, TaskDataPipeline, TaskML,
}
