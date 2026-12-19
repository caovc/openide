# Synthetic SAS format catalog generated with ReadStat's SAS7BCAT writer.
# One READSTAT_TYPE_DOUBLE label set named RESPONSE maps 1 to Yes and 2 to No.
# haven writes the data below but has no public writer for format catalogs.
if (!requireNamespace("haven", quietly = TRUE) || !"write_sas" %in% getNamespaceExports("haven")) {
  cat("no haven")
} else local({
  catalog <- paste0(
    "H4sIAAAAAAACA+3YsWrCQBzH8b+2Q90MOLhV8gCSgBQcj5KUQkwkl0E3QTq46FAKrt07delj",
    "dOgs1i4dfQGfwMlHMFKLiaYqhG7fD/z5cf/7D8fddiI7X8vn/kfFmE9er6T0bb9Ur8uGKWJK",
    "QWw5qpJaaaVr7r3nuEHYUpGu/UVOuFWR8oK7zVzv7X2hEpl2GVf5J34165Zt2S0rzkacN95g",
    "+DQWAAAAAAAAAADy6Xg63H5Lnyng0gAAAAAAAAAAAAD8g9lBJ3R0O/C1kz1f3FY+1YzedLW/",
    "W0jsfu5NX0j34TFxKn/EWwIAAAAAILIGbByoXwBEAAA="
  )
  writeBin(memDecompress(jsonlite::base64_dec(catalog), type = "gzip"), "formats.sas7bcat")
  answer <- structure(c(1, 2, 1), format.sas = "RESPONSE", label = "Your answer")
  suppressWarnings(haven::write_sas(data.frame(answer = answer), "answers.sas7bdat"))
})
