#!/bin/sh
set -eu

JAR="${ANTLR_JAR:-$HOME/.m2/repository/org/antlr/antlr4/4.13.2/antlr4-4.13.2-complete.jar}"

exec java -jar "$JAR" -Dlanguage=Go -visitor -package oracle -o . PlSqlLexer.g4 PlSqlParser.g4
