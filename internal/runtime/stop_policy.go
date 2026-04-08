package runtime

type stopDecision string

const (
	stopDecisionComplete stopDecision = "complete"
	stopDecisionContinue stopDecision = "continue"
	stopDecisionAskUser  stopDecision = "ask_user"
	stopDecisionStalled  stopDecision = "stalled"
)

type stopPolicy struct{}

type stopPolicyResult struct {
	Decision stopDecision
	Reason   string
}

func newStopPolicy() *stopPolicy {
	return &stopPolicy{}
}

func (p *stopPolicy) Evaluate(snapshot progressSnapshot) stopPolicyResult {
	if len(snapshot.OpenTasks)+len(snapshot.RunningTasks) > 0 {
		return stopPolicyResult{
			Decision: stopDecisionContinue,
			Reason:   "仍然存在未完成任务，需要继续执行",
		}
	}

	if len(snapshot.BlockedTasks) > 0 {
		return stopPolicyResult{
			Decision: stopDecisionStalled,
			Reason:   "存在阻塞任务，当前流程无法继续自动推进",
		}
	}

	if snapshot.AssistantAsksUser {
		return stopPolicyResult{
			Decision: stopDecisionAskUser,
			Reason:   "assistant 明确向用户请求补充信息",
		}
	}

	if snapshot.AssistantClaimsCompletion && !snapshot.HasVerificationEvidence {
		return stopPolicyResult{
			Decision: stopDecisionContinue,
			Reason:   "assistant 宣称完成，但当前缺少可验证证据",
		}
	}

	return stopPolicyResult{
		Decision: stopDecisionComplete,
		Reason:   "当前没有未完成任务，也没有阻塞或待确认信息",
	}
}
