// class ImageClassify {
//   category string
// }

function ReadImage(image: image) -> string {
  client ZaiGLMV
  prompt #"
    {# start a user message #}
    {{ _.role("user") }}

    Read the page image and extract the text:
    {{ image }}

    {# special macro to print the output schema instructions. #}
    {{ ctx.output_format }}
  "#
}

// Test when the input is an image
test ReadImageTest {
  functions [ReadImage]
  args {
    image { url "https://m.media-amazon.com/images/I/61gIV7wTbiL._SL1024_.jpg"}
  }
}

test ReadImageOCRTest {
  functions [ReadImage]
  args {
    image { file "../IMG_7557.jpeg"}
  }
}


class Receipt {
  establishment_name string
  date string @description("ISO8601 formatted date")
  total int @description("The total amount of the receipt")
  currency string
  items Item[] @description("The items on the receipt")
}

class Item {
  name string
  price float
  quantity int @description("If not specified, assume 1")
}

function ExtractReceipt(receipt: image) -> Receipt {
  // see clients.baml
  client ZaiGLMV
  prompt #"
    {# start a user message #}
    {{ _.role("user") }}

    Extract info from this receipt:
    {{ receipt }}

    {# special macro to print the output schema instructions. #}
    {{ ctx.output_format }}
  "#
}

// Test when the input is an image
test ImageReceiptTest {
  functions [ExtractReceipt]
  args {
    receipt { url "https://i.redd.it/adzt4bz4llfc1.jpeg"}
  }
}