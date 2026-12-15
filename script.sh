#!/bin/bash

# Для linux
# Вывод времени для сортировки
LS_TIME=(--time-style=long-iso)
# Вывод в обратном порядке
REV_CMD=(tac)

# У Меня мак так что не работает, делаю проверку чтобы работало
if [[ "$(uname -s)" == "Darwin" ]]; then
    LS_TIME=(-D "%Y-%m-%d %H:%M")
    REV_CMD=(tail -r)
fi

SORT_BY=()
REVERSE=false
OUT_FILE="out"

# Сначала получаю флаги от пользователя
# Про флаги, тут пока что 3:
# s -> сортировка по чему то, с обязательным указанием по чем сортировка.
# r -> reverse
# o -> в какой файл выводить (стандарт out.txt)
# цикл while с выводом в opt
while getopts ":s:ro:" opt; do
  # Проверка чему opt соответствует
  case "$opt" in
    # вносим или меняем данные
    s) SORT_BY+=("$OPTARG") ;;
    r) REVERSE=true ;;
    o) OUT_FILE="$OPTARG" ;;
    # Ошибка что нет аргумента в флаге -s или -o (выводится какой из OPTARG)
    :) echo "Ошибка: флаг -$OPTARG требует аргумент" >&2; exit 1 ;;
    # И так понятна ошибка
    ?) echo "Ошибка: неизвестный флаг -$OPTARG" >&2; exit 1 ;;
  # конец проверки
  esac
# конец цикла
done

# Проверка что массив пустой, без сортировки
if [[ ${#SORT_BY[@]} -eq 0 ]]; then
    # Тогда просто пишем ls
    if [[ "$REVERSE" == true ]]; then
      ls -lr > "$OUT_FILE.txt"
    else
      ls -l > "$OUT_FILE.txt"
    fi
    echo "Создался файл $OUT_FILE.txt"
    exit 0
fi

# Так всё что можно внести в sort (сейчас хранится в SORT_BY) надо переделать для команды sort с помощью массива
ARGS=()
for teg in "${SORT_BY[@]}"; do
  case "$teg" in
    # Права доступа
    permissions) ARGS+=("-k1,1") ;;
    # Количество ссылок
    links) ARGS+=("-k2,2n") ;;
    # Пользователь файла
    user) ARGS+=("-k3,3") ;;
    # Группа
    group) ARGS+=("-k4,4") ;;
    # Размер
    size) ARGS+=("-k5,5n") ;;
    # Время
    date) ARGS+=("-k6,7") ;;
    # название
    name) ARGS+=(-k8) ;;
    # остальное, ошибка
    *) echo "неизвестное поле сортировки: $teg" >&2
    exit 1 ;;
  esac
done
if [[ "$REVERSE" == true ]] ; then
  ls -l -U "${LS_TIME[@]}" | tail -n +2 | sort "${ARGS[@]}" | "${REV_CMD[@]}" > "$OUT_FILE.txt"
else
  ls -l -U "${LS_TIME[@]}" | tail -n +2 | sort "${ARGS[@]}" > "$OUT_FILE.txt"
fi
echo "Создался файл $OUT_FILE.txt"
exit 0