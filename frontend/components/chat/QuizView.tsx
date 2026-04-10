"use client";

import { useState } from "react";
import { CheckCircle, XCircle, Trophy } from "lucide-react";
import { QuizQuestion } from "@/lib/types";
import { useT } from "@/lib/I18nContext";

interface QuizViewProps {
  questions: QuizQuestion[];
  onClose: () => void;
}

export function QuizView({ questions, onClose }: QuizViewProps) {
  const { t } = useT();
  const [answers, setAnswers] = useState<Record<number, string>>({});
  const [submitted, setSubmitted] = useState(false);

  const score = submitted
    ? questions.filter((q, i) => answers[i] === q.answer).length
    : 0;

  return (
    <div className="flex flex-col h-full">
      <div className="flex items-center justify-between p-4 border-b border-gray-100">
        <h2 className="font-semibold text-gray-800">{t.quiz.title(questions.length)}</h2>
        <button onClick={onClose} className="text-sm text-gray-500 hover:text-gray-700">
          ✕ {t.quiz.close}
        </button>
      </div>

      <div className="flex-1 overflow-y-auto p-4 space-y-6">
        {submitted && (
          <div className="bg-violet-50 border border-violet-200 rounded-2xl p-4 text-center">
            <Trophy className="w-8 h-8 text-violet-600 mx-auto mb-2" />
            <p className="font-bold text-violet-800 text-lg">{t.quiz.score(score, questions.length)}</p>
            <p className="text-sm text-violet-600">
              {score === questions.length
                ? t.quiz.perfect
                : score >= questions.length * 0.7
                ? t.quiz.great
                : t.quiz.keep}
            </p>
          </div>
        )}

        {questions.map((q, i) => (
          <div key={i} className="bg-white rounded-2xl border border-gray-100 p-5">
            <p className="font-medium text-gray-800 mb-4">
              {i + 1}. {q.question}
            </p>

            <div className="space-y-2">
              {q.options.map((option) => {
                const isSelected = answers[i] === option;
                const isCorrect = option === q.answer;
                let className =
                  "flex items-center gap-3 p-3 rounded-xl border cursor-pointer transition-all text-sm ";

                if (submitted) {
                  if (isCorrect) {
                    className += "border-green-300 bg-green-50 text-green-800";
                  } else if (isSelected && !isCorrect) {
                    className += "border-red-300 bg-red-50 text-red-800";
                  } else {
                    className += "border-gray-200 text-gray-500";
                  }
                } else if (isSelected) {
                  className += "border-violet-400 bg-violet-50 text-violet-800";
                } else {
                  className += "border-gray-200 hover:border-violet-300 hover:bg-violet-50 text-gray-700";
                }

                return (
                  <div
                    key={option}
                    className={className}
                    onClick={() => !submitted && setAnswers((a) => ({ ...a, [i]: option }))}
                  >
                    <div
                      className={`w-5 h-5 rounded-full border-2 shrink-0 flex items-center justify-center ${
                        isSelected ? "border-violet-500" : "border-gray-300"
                      }`}
                    >
                      {isSelected && <div className="w-2.5 h-2.5 rounded-full bg-violet-500" />}
                    </div>
                    <span>{option}</span>
                    {submitted && isCorrect && (
                      <CheckCircle className="w-4 h-4 text-green-600 ml-auto" />
                    )}
                    {submitted && isSelected && !isCorrect && (
                      <XCircle className="w-4 h-4 text-red-500 ml-auto" />
                    )}
                  </div>
                );
              })}
            </div>

            {submitted && (
              <div className="mt-3 p-3 bg-blue-50 border border-blue-200 rounded-lg text-sm text-blue-700">
                <strong>{t.quiz.explanation}:</strong> {q.explanation}
              </div>
            )}
          </div>
        ))}
      </div>

      {!submitted && (
        <div className="p-4 border-t border-gray-100">
          <button
            onClick={() => setSubmitted(true)}
            disabled={Object.keys(answers).length < questions.length}
            className="w-full py-3 bg-violet-600 hover:bg-violet-700 disabled:bg-gray-200 disabled:text-gray-400 text-white rounded-xl font-medium transition-colors text-sm"
          >
            {t.quiz.submit(Object.keys(answers).length, questions.length)}
          </button>
        </div>
      )}
    </div>
  );
}
