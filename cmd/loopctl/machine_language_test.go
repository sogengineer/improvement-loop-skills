package main

import (
	"bytes"
	"testing"
)

func TestTheHookUsageFollowsTheLanguageOfTheMachine(t *testing.T) {
	for locale, want := range map[string]string{
		"ja_JP.UTF-8": "使い方: loopctl hook <comment-policy｜pr-permission｜property-guard｜ui-principles>\n",
		"en_US.UTF-8": "Usage: loopctl hook <comment-policy|pr-permission|property-guard|ui-principles>\n",
	} {
		t.Setenv("LC_ALL", locale)
		var out, errOut bytes.Buffer
		if code := runHook(nil, nil, &out, &errOut); code != 2 || errOut.String() != want {
			t.Errorf("%s: %d %q（期待 %q）", locale, code, errOut.String(), want)
		}
	}
}
