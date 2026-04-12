package skills

import (
	"context"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type searchInput struct {
	Query string `json:"query" jsonschema:"required" jsonschema_description:"Search query for matching skills"`
}

type loadInput struct {
	Name string `json:"name" jsonschema:"required" jsonschema_description:"Skill name to load"`
}

// NewListTool returns a read-only tool that lists available skills.
func NewListTool(index *Index) (einotool.InvokableTool, error) {
	if index == nil {
		index = &Index{}
	}

	return utils.InferTool("skills_list", "列出可用的 skills。", func(ctx context.Context, input struct{}) (string, error) {
		return index.FormatList(listLimit, true), nil
	})
}

// NewSearchTool returns a read-only tool that searches skills by query.
func NewSearchTool(index *Index) (einotool.InvokableTool, error) {
	if index == nil {
		index = &Index{}
	}

	return utils.InferTool("skills_search", "按关键词搜索可用的 skills。", func(ctx context.Context, input searchInput) (string, error) {
		return index.FormatSearch(input.Query, true), nil
	})
}

// NewLoadTool returns a read-only tool that loads a skill's instructions.
func NewLoadTool(index *Index) (einotool.InvokableTool, error) {
	if index == nil {
		index = &Index{}
	}

	return utils.InferTool("skill_load", "加载指定 skill 的说明。", func(ctx context.Context, input loadInput) (string, error) {
		return index.FormatLoad(input.Name)
	})
}
