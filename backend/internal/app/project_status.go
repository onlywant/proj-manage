package app

import "fmt"

func projectStatuses() []string {
	return []string{"申报中", "申报失败", "申报成功", "执行中", "已结题", "已验收", "已完成", "已终止"}
}

func validateProjectStatus(status string) error {
	for _, allowed := range projectStatuses() {
		if status == allowed {
			return nil
		}
	}
	return fmt.Errorf("项目状态只能为申报中、申报失败、申报成功、执行中、已结题、已验收、已完成或已终止")
}

func validateStatusConfig(statuses []string) error {
	if len(statuses) == 0 {
		return nil // Clients may omit this fixed dictionary when editing other settings.
	}
	seen := map[string]bool{}
	for _, status := range statuses {
		if err := validateProjectStatus(status); err != nil {
			return err
		}
		seen[status] = true
	}
	if len(statuses) != len(projectStatuses()) || len(seen) != len(projectStatuses()) {
		return fmt.Errorf("项目状态固定为申报中、申报失败、申报成功、执行中、已结题、已验收、已完成、已终止，不可增删")
	}
	return nil
}
