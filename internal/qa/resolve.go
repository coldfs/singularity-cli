package qa

import (
	"fmt"
	"strconv"
	"strings"
)

// JobName — имя, под которым джобы этого проекта видны в списке джоб
// сервера (skydeployId, при его отсутствии — name).
func (p DeployProject) JobName() string {
	if p.SkydeployID != "" {
		return p.SkydeployID
	}
	return p.Name
}

// ResolveProject находит Проект деплоя по аргументу CLI: числовой id либо
// точное (регистронезависимое) совпадение name/skydeployId. При промахе
// ошибка перечисляет проекты с похожими именами.
func ResolveProject(projects []DeployProject, arg string) (DeployProject, error) {
	if id, err := strconv.Atoi(arg); err == nil {
		for _, p := range projects {
			if p.ID == id {
				return p, nil
			}
		}
		return DeployProject{}, fmt.Errorf("проект деплоя с id %d не найден", id)
	}
	q := strings.ToLower(arg)
	var similar []string
	for _, p := range projects {
		name, sky := strings.ToLower(p.Name), strings.ToLower(p.SkydeployID)
		if name == q || sky == q {
			return p, nil
		}
		if strings.Contains(name, q) || strings.Contains(sky, q) {
			similar = append(similar, fmt.Sprintf("%d %s (%s)", p.ID, p.Name, p.SkydeployID))
		}
	}
	if len(similar) > 0 {
		return DeployProject{}, fmt.Errorf("проект деплоя %q не найден; похожие:\n  %s", arg, strings.Join(similar, "\n  "))
	}
	return DeployProject{}, fmt.Errorf("проект деплоя %q не найден (см. qa projects)", arg)
}
