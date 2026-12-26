package providers

import (
	"encoding/json/jsontext"
	"testing"
)

func TestDnevnikRUParsingFixtures(t *testing.T) {
	marksRaw := jsontext.Value(`{
		"marks": [
			{
				"id": "m1",
				"subjectId": "s1",
				"subjectName": "Алгебра",
				"value": "5",
				"coefficient": 2,
				"typeName": "Контрольная работа",
				"teacher": {"lastName": "Иванова", "firstName": "Анна", "middleName": "Петровна"},
				"date": "2026-10-12"
			},
			{
				"id": "m2",
				"subjectId": "s1",
				"subjectName": "Алгебра",
				"value": "4",
				"isFinal": true,
				"periodIndex": 1,
				"periodName": "1 четверть",
				"date": "2026-10-28"
			},
			{
				"id": "m3",
				"subjectId": "s2",
				"subjectName": "Физика",
				"value": "Н",
				"comment": "Болезнь",
				"date": "2026-10-14"
			},
			{
				"id": "m4",
				"subjectId": "s2",
				"subjectName": "Физика",
				"value": "!",
				"comment": "Забыл тетрадь",
				"topic": "Кинематика",
				"date": "2026-10-15"
			}
		]
	}`)
	grades, att, rems, subs, finals := parseDnevnikRUMarksAndFinals(marksRaw)
	if len(grades) != 1 || grades[0].Value100 != 500 || grades[0].Weight != 2 {
		t.Fatalf("unexpected grades: %+v", grades)
	}
	if len(finals) != 1 || finals[0].Value100 != 400 || finals[0].PeriodIndex != 1 {
		t.Fatalf("unexpected finals: %+v", finals)
	}
	if len(att) != 1 || att[0].RawCode != "Н" {
		t.Fatalf("unexpected attendance: %+v", att)
	}
	if len(rems) != 1 || rems[0].Text != "Забыл тетрадь" || rems[0].Topic != "Кинематика" {
		t.Fatalf("unexpected remarks: %+v", rems)
	}
	if len(subs) == 0 || subs[0].Teacher != "Иванова Анна Петровна" {
		t.Fatalf("expected teacher full name, got: %+v", subs)
	}

	lessonsRaw := jsontext.Value(`{
		"lessons": [
			{"id": "l1", "date": "2026-10-12", "number": 1, "startTime": "08:30", "endTime": "09:15", "subjectName": "Алгебра", "teacherName": "Иванова А.П.", "cabinet": "302"}
		]
	}`)
	ls := parseDnevnikRULessons(lessonsRaw)
	if len(ls) != 1 || ls[0].Room != "302" || ls[0].Teacher != "Иванова А.П." {
		t.Fatalf("unexpected lessons: %+v", ls)
	}
}

func TestEljurParsingFixtures(t *testing.T) {
	diaryRaw := jsontext.Value(`{
		"response": {
			"result": {
				"students": {
					"101": {
						"days": {
							"20261012": {
								"items": {
									"1": {
										"num": 1,
										"name": "Химия",
										"teacher": {"fullName": "Петров Сергей Игоревич"},
										"starttime": "09:25",
										"endtime": "10:10",
										"room": "215",
										"topic": "Кислоты",
										"homework": {"0": {"value": "§ 5 упр. 3"}},
										"assessments": [
											{"value": "5", "weight": 1.5, "comment": "С/р"},
											{"value": "Н", "comment": "Отсутствовал"}
										]
									}
								}
							}
						}
					}
				}
			}
		}
	}`)
	grades, hws, ls, att, _, subs := parseEljurDiary(diaryRaw)
	if len(grades) != 1 || grades[0].Value100 != 500 || grades[0].Weight != 1.5 {
		t.Fatalf("unexpected eljur grades: %+v", grades)
	}
	if len(hws) != 1 || hws[0].Task != "§ 5 упр. 3" {
		t.Fatalf("unexpected eljur hw: %+v", hws)
	}
	if len(ls) != 1 || ls[0].Teacher != "Петров Сергей Игоревич" || ls[0].Room != "215" {
		t.Fatalf("unexpected eljur lessons: %+v", ls)
	}
	if len(att) != 1 {
		t.Fatalf("unexpected eljur attendance: %+v", att)
	}
	if len(subs) != 1 || subs[0].Teacher != "Петров Сергей Игоревич" {
		t.Fatalf("unexpected eljur subjects: %+v", subs)
	}

	finalsRaw := jsontext.Value(`{
		"response": {
			"result": {
				"students": {
					"101": {
						"lessons": [
							{"name": "Химия", "period": "1 триместр", "final": "5"}
						]
					}
				}
			}
		}
	}`)
	finals := parseEljurFinalGrades(finalsRaw)
	if len(finals) != 1 || finals[0].Value100 != 500 {
		t.Fatalf("unexpected eljur finals: %+v", finals)
	}
}

func TestNetCityParsingFixtures(t *testing.T) {
	raw := jsontext.Value(`{
		"weekDays": [
			{
				"date": "2026-10-12",
				"lessons": [
					{
						"classmeetingId": "cm-1",
						"number": 2,
						"startTime": "09:30",
						"endTime": "10:15",
						"subjectName": "История",
						"teachers": ["Сидорова Мария Олеговна"],
						"room": "108",
						"assignments": [
							{
								"id": "a-1",
								"assignmentName": "Читать § 7",
								"dueDate": "2026-10-14",
								"typeName": "Контрольная",
								"assignWeight": 2,
								"mark": {"mark": "4", "teacherComment": "Хорошо"}
							}
						]
					}
				]
			}
		],
		"finalMarks": [
			{"id": "fm-1", "subjectName": "История", "periodIndex": 1, "periodName": "1 четверть", "mark": "5"}
		]
	}`)
	grades, hws, ls, _, _, subs, finals := parseNetCityDiaryFull(raw)
	if len(grades) != 1 || grades[0].Value100 != 400 || grades[0].Weight != 2 {
		t.Fatalf("unexpected netcity grades: %+v", grades)
	}
	if len(hws) != 1 || hws[0].Task != "Читать § 7" {
		t.Fatalf("unexpected netcity hw: %+v", hws)
	}
	if len(ls) != 1 || ls[0].Teacher != "Сидорова Мария Олеговна" {
		t.Fatalf("unexpected netcity lessons: %+v", ls)
	}
	if len(subs) != 1 || subs[0].Teacher != "Сидорова Мария Олеговна" {
		t.Fatalf("unexpected netcity subjects: %+v", subs)
	}
	if len(finals) != 1 || finals[0].Value100 != 500 {
		t.Fatalf("unexpected netcity finals: %+v", finals)
	}
}
