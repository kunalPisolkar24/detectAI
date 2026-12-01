package engine

func credentials(plane string) map[string]string {
	if plane != "floci" {
		return nil
	}
	return map[string]string{
		"AWS_ACCESS_KEY_ID":     "test",
		"AWS_SECRET_ACCESS_KEY": "test",
		"AWS_SESSION_TOKEN":     "",
	}
}
