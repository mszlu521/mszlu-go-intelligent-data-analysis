package main

import "crypto/subtle"

func Authenticate(token string) (Principal, error) {
	type identity struct {
		token string
		p     Principal
	}
	identities := []identity{
		{"training-east-token", Principal{"east-operator", "alpha", []string{"华东"}}},
		{"training-admin-token", Principal{"alpha-analyst", "alpha", []string{"华东", "华南"}}},
		{"training-beta-token", Principal{"beta-analyst", "beta", []string{"华东"}}},
	}
	for _, entry := range identities {
		if subtle.ConstantTimeCompare([]byte(token), []byte(entry.token)) == 1 {
			return entry.p, nil
		}
	}
	return Principal{}, problem("unauthorized", "请使用有效的本地教学身份")
}
