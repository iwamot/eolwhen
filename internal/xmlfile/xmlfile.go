package xmlfile

import "io"

// end is what the decoder answers where a document ends.
var end = io.EOF

// asItIs tells the decoder that the text is UTF-8, whatever it declares.
func asItIs(_ string, in io.Reader) (io.Reader, error) { return in, nil }
