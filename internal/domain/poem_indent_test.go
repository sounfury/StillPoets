package domain

import (
	"math"
	"reflect"
	"testing"
)

func TestPoemCommonIndentAndNormalize(t *testing.T) {
	t.Run("strip uniform 4em indent like Baudelaire EPUB", func(t *testing.T) {
		stanzas := []Stanza{
			{Lines: []string{
				"　　　　你说，阿加特[2]，你的心可曾高飞，",
				"　　　　远离这丑恶城市的黑色海洋，",
				"　　　　朝着另一个海洋，迸射着光辉，",
			}},
			{Lines: []string{
				"　　　　海，浩瀚的海，抚慰我们的劳动！",
			}},
		}
		if got := PoemCommonIndentEm(stanzas); math.Abs(float64(got-4.0)) > 0.01 {
			t.Fatalf("PoemCommonIndentEm = %.2f, want 4.0", got)
		}
		NormalizeStanzaIndents(stanzas)
		want := []Stanza{
			{Lines: []string{
				"你说，阿加特[2]，你的心可曾高飞，",
				"远离这丑恶城市的黑色海洋，",
				"朝着另一个海洋，迸射着光辉，",
			}},
			{Lines: []string{
				"海，浩瀚的海，抚慰我们的劳动！",
			}},
		}
		if !reflect.DeepEqual(stanzas, want) {
			t.Fatalf("normalized = %#v, want %#v", stanzas, want)
		}
	})

	t.Run("preserve relative staircase indent after removing common baseline", func(t *testing.T) {
		stanzas := []Stanza{
			{Lines: []string{
				"　　第一行基准两格",
				"　　　　第二行多缩两格",
				"　　第三行回到基准",
			}},
		}
		NormalizeStanzaIndents(stanzas)
		want := []Stanza{
			{Lines: []string{
				"第一行基准两格",
				"　　第二行多缩两格",
				"第三行回到基准",
			}},
		}
		if !reflect.DeepEqual(stanzas, want) {
			t.Fatalf("relative indent = %#v, want %#v", stanzas, want)
		}
	})

	t.Run("keep true staircase starting at zero untouched", func(t *testing.T) {
		orig := []Stanza{{Lines: []string{"第一行齐左", "　　第二行两格", "　　　　第三行四格"}}}
		stanzas := []Stanza{{Lines: append([]string(nil), orig[0].Lines...)}}
		if got := PoemCommonIndentEm(stanzas); got != 0 {
			t.Fatalf("PoemCommonIndentEm = %.2f, want 0", got)
		}
		NormalizeStanzaIndents(stanzas)
		if !reflect.DeepEqual(stanzas, orig) {
			t.Fatalf("true staircase modified: %#v", stanzas)
		}
	})

	t.Run("section markers do not block uniform indent stripping", func(t *testing.T) {
		stanzas := []Stanza{
			{Lines: []string{"I", "　　　　第一句诗", "　　　　第二句诗"}},
			{Lines: []string{"* * *", "　　　　第三句诗"}},
		}
		NormalizeStanzaIndents(stanzas)
		want := []Stanza{
			{Lines: []string{"I", "第一句诗", "第二句诗"}},
			{Lines: []string{"* * *", "第三句诗"}},
		}
		if !reflect.DeepEqual(stanzas, want) {
			t.Fatalf("section marker normalize = %#v, want %#v", stanzas, want)
		}
	})

	t.Run("single line poem keeps its indent", func(t *testing.T) {
		stanzas := []Stanza{{Lines: []string{"　　　单行诗"}}}
		if got := PoemCommonIndentEm(stanzas); got != 0 {
			t.Fatalf("single line PoemCommonIndentEm = %.2f, want 0", got)
		}
	})
}
