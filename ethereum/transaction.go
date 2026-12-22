package ethereum

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/MixinNetwork/go-safe-sdk/bitcoin"
	"github.com/MixinNetwork/go-safe-sdk/ethereum/abi"
	mc "github.com/MixinNetwork/mixin/common"
	ga "github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/crypto/sha3"
)

// gnosis safe
// https://github.com/safe-global/safe-core-sdk/blob/main/guides/integrating-the-safe-core-sdk.md
// execTransaction(address to, uint256 value, bytes data, uint8 operation, uint256 safeTxGas, uint256 baseGas, uint256 gasPrice, address gasToken, address refundReceiver, bytes signatures)

type SafeTransaction struct {
	TxHash         string
	ChainID        int64
	SafeAddress    string
	Destination    common.Address
	Value          *big.Int
	Data           []byte
	Operation      uint8
	SafeTxGas      *big.Int
	BaseGas        *big.Int
	GasPrice       *big.Int
	GasToken       common.Address
	RefundReceiver common.Address
	Nonce          *big.Int
	Message        []byte
	Signatures     [][]byte
}

type Output struct {
	TokenAddress string
	Destination  string
	Amount       *big.Int
}

func CreateTransactionFromOutputs(ctx context.Context, typ int, chainId int64, id, safeAddress string, outputs []*Output, nonce *big.Int) (*SafeTransaction, error) {
	switch {
	case len(outputs) > 1 && typ == TypeMultiSendTx:
		return CreateMultiSendTransaction(ctx, chainId, id, safeAddress, outputs, nonce)
	case len(outputs) == 1:
		o := outputs[0]
		return CreateTransaction(ctx, typ, chainId, id, safeAddress, o.Destination, o.TokenAddress, o.Amount.String(), nonce)
	default:
		return nil, fmt.Errorf("invalid outputs to create safe transaction")
	}
}

func CreateTransaction(ctx context.Context, typ int, chainID int64, id, safeAddress, destination, tokenAddress, amount string, nonce *big.Int) (*SafeTransaction, error) {
	if nonce == nil {
		return nil, fmt.Errorf("Invalid ethereum transaction nonce")
	}
	value, ok := new(big.Int).SetString(amount, 10)
	if !ok {
		return nil, fmt.Errorf("Fail to parse value to big.Int")
	}
	tx := &SafeTransaction{
		ChainID:        chainID,
		SafeAddress:    safeAddress,
		Destination:    common.HexToAddress(destination),
		Value:          value,
		Operation:      operationTypeCall,
		SafeTxGas:      big.NewInt(0),
		BaseGas:        big.NewInt(0),
		GasPrice:       big.NewInt(0),
		GasToken:       common.HexToAddress(EthereumEmptyAddress),
		RefundReceiver: common.HexToAddress(EthereumEmptyAddress),
		Nonce:          nonce,
		Signatures:     make([][]byte, 3),
	}
	switch typ {
	case TypeETHTx:
	case TypeERC20Tx:
		norm := NormalizeAddress(tokenAddress)
		if norm == "" {
			return nil, fmt.Errorf("invalid ERC20 address %s for TypeERC20Tx", tokenAddress)
		}
		tx.Destination = common.HexToAddress(norm)
		tx.Value = big.NewInt(0)
		tx.Data = GetERC20TxData(destination, value)
	default:
		return nil, fmt.Errorf("invalid safe transaction type: %d", typ)
	}
	tx.Message = tx.GetTransactionHash()
	tx.TxHash = tx.Hash(id)
	return tx, nil
}

func CreateMultiSendTransaction(ctx context.Context, chainID int64, id, safeAddress string, outputs []*Output, nonce *big.Int) (*SafeTransaction, error) {
	if nonce == nil {
		return nil, fmt.Errorf("Invalid ethereum transaction nonce")
	}
	tx := &SafeTransaction{
		ChainID:        chainID,
		SafeAddress:    safeAddress,
		Destination:    common.HexToAddress(EthereumMultiSendAddress),
		Value:          big.NewInt(0),
		Data:           GetMultiSendData(outputs),
		Operation:      operationTypeDelegateCall,
		SafeTxGas:      big.NewInt(0),
		BaseGas:        big.NewInt(0),
		GasPrice:       big.NewInt(0),
		GasToken:       common.HexToAddress(EthereumEmptyAddress),
		RefundReceiver: common.HexToAddress(EthereumEmptyAddress),
		Nonce:          nonce,
		Signatures:     make([][]byte, 3),
	}
	tx.Message = tx.GetTransactionHash()
	tx.TxHash = tx.Hash(id)
	return tx, nil
}

// Deprecated: Atomic Safe accounts enable the Guard during deployment.
// Use GetAccountApprovalHash for the holder's off-chain approval.
func CreateEnableGuardTransaction(ctx context.Context, chainID int64, id, safeAddress, observerAddress string, timelock *big.Int) (*SafeTransaction, error) {
	if timelock == nil {
		return nil, fmt.Errorf("invalid timelock: %d", timelock)
	}
	zero := big.NewInt(0)
	tx := &SafeTransaction{
		ChainID:        chainID,
		SafeAddress:    safeAddress,
		Destination:    common.HexToAddress(EthereumMultiSendAddress),
		Value:          zero,
		Operation:      operationTypeDelegateCall,
		SafeTxGas:      zero,
		BaseGas:        zero,
		GasPrice:       zero,
		GasToken:       common.HexToAddress(EthereumEmptyAddress),
		RefundReceiver: common.HexToAddress(EthereumEmptyAddress),
		Nonce:          zero,
		Signatures:     make([][]byte, 3),
	}
	tx.Data = tx.GetEnableGuradData(observerAddress, timelock)
	tx.Message = tx.GetTransactionHash()
	tx.TxHash = tx.Hash(id)
	return tx, nil
}

func (tx *SafeTransaction) Hash(id string) string {
	var txData []byte
	txData = append(txData, []byte(id)...)
	txData = append(txData, tx.Message...)
	hash := crypto.Keccak256(txData)
	return hex.EncodeToString(hash)
}

func (tx *SafeTransaction) Marshal() []byte {
	enc := mc.NewEncoder()
	enc.WriteUint64(uint64(tx.ChainID))
	enc.WriteUint64(uint64(tx.Operation))
	bitcoin.WriteBytes(enc, []byte(tx.TxHash))
	bitcoin.WriteBytes(enc, []byte(tx.SafeAddress))
	bitcoin.WriteBytes(enc, tx.Destination.Bytes())
	bitcoin.WriteBytes(enc, tx.Value.Bytes())
	bitcoin.WriteBytes(enc, tx.Data)
	bitcoin.WriteBytes(enc, tx.Nonce.Bytes())
	bitcoin.WriteBytes(enc, tx.Message)

	var signatures []string
	for _, sig := range tx.Signatures {
		signatures = append(signatures, hex.EncodeToString(sig))
	}
	sigs := strings.Join(signatures, ",")
	bitcoin.WriteBytes(enc, []byte(sigs))
	return enc.Bytes()
}

func UnmarshalSafeTransaction(b []byte) (*SafeTransaction, error) {
	dec := mc.NewDecoder(b)
	chainID, err := dec.ReadUint64()
	if err != nil {
		return nil, err
	}
	operation, err := dec.ReadUint64()
	if err != nil {
		return nil, err
	}
	hash, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	safeAddress, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	destination, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	valueByte, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	data, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	nonce, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	msg, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	signature, err := dec.ReadBytes()
	if err != nil {
		return nil, err
	}
	sigsStr := strings.Split(string(signature), ",")
	if len(sigsStr) > 3 {
		return nil, fmt.Errorf("invalid signature count %d", len(sigsStr))
	}

	signatures := make([][]byte, 3)
	for i, s := range sigsStr {
		if s == "" {
			continue
		}
		sig, err := hex.DecodeString(s)
		if err != nil {
			return nil, err
		}
		signatures[i] = sig
	}

	tx := &SafeTransaction{
		TxHash:         string(hash),
		ChainID:        int64(chainID),
		SafeAddress:    string(safeAddress),
		Destination:    common.BytesToAddress(destination),
		Value:          new(big.Int).SetBytes(valueByte),
		Data:           data,
		Operation:      uint8(operation),
		SafeTxGas:      new(big.Int).SetInt64(0),
		BaseGas:        new(big.Int).SetInt64(0),
		GasPrice:       new(big.Int).SetInt64(0),
		GasToken:       common.HexToAddress(EthereumEmptyAddress),
		RefundReceiver: common.HexToAddress(EthereumEmptyAddress),
		Nonce:          new(big.Int).SetBytes(nonce),
		Message:        msg,
		Signatures:     signatures,
	}
	if len(tx.Message) != 32 {
		return nil, fmt.Errorf("invalid safe transaction message length: %d", len(tx.Message))
	}
	if subtle.ConstantTimeCompare(tx.Message, tx.GetTransactionHash()) != 1 {
		return nil, fmt.Errorf("safe transaction message does not match transaction hash")
	}
	return tx, nil
}

func (tx *SafeTransaction) ExtractOutputs() ([]*Output, error) {
	if tx == nil || tx.Value == nil {
		return nil, fmt.Errorf("invalid nil safe transaction value")
	}
	switch tx.Operation {
	case operationTypeDelegateCall:
		return tx.ParseMultiSendData()
	case operationTypeCall:
	default:
		return nil, fmt.Errorf("invalid safe transaction operation: %d", tx.Operation)
	}

	if tx.Destination == (common.Address{}) {
		return nil, fmt.Errorf("invalid safe transaction destination")
	}
	if len(tx.Data) == 0 {
		if tx.Value.Sign() <= 0 {
			return nil, fmt.Errorf("invalid native transfer amount: %s", tx.Value)
		}
		return []*Output{{
			TokenAddress: EthereumEmptyAddress,
			Destination:  tx.Destination.Hex(),
			Amount:       new(big.Int).Set(tx.Value),
		}}, nil
	}
	if tx.Value.Sign() != 0 {
		return nil, fmt.Errorf("invalid ERC20 transaction value: %s", tx.Value)
	}
	return parseERC20Output(tx.Destination, tx.Data)
}

func parseERC20Output(token common.Address, data []byte) ([]*Output, error) {
	if token == (common.Address{}) {
		return nil, fmt.Errorf("invalid ERC20 token address")
	}
	if len(data) != 68 || hex.EncodeToString(data[:4]) != functionERC20Transfer {
		return nil, fmt.Errorf("invalid ERC20 transfer data: %d", len(data))
	}
	if !bytes.Equal(data[4:16], make([]byte, 12)) {
		return nil, fmt.Errorf("non-canonical ERC20 transfer destination")
	}
	destination := common.BytesToAddress(data[16:36])
	if destination == (common.Address{}) {
		return nil, fmt.Errorf("invalid ERC20 transfer destination")
	}
	amount := new(big.Int).SetBytes(data[36:68])
	if amount.Sign() <= 0 {
		return nil, fmt.Errorf("invalid ERC20 transfer amount: %s", amount)
	}
	return []*Output{{
		TokenAddress: token.Hex(),
		Destination:  destination.Hex(),
		Amount:       amount,
	}}, nil
}

func (tx *SafeTransaction) GetTransactionHash() []byte {
	safeTxHash := crypto.Keccak256(packSafeTransactionArguments(tx))
	domain := packDomainSeparatorArguments(tx.ChainID, tx.SafeAddress)
	domainSeparator := crypto.Keccak256(domain)
	var txData []byte
	txData = append(txData, []byte{0x19, 0x01}...)
	txData = append(txData, domainSeparator...)
	txData = append(txData, safeTxHash...)
	hash := crypto.Keccak256(txData)
	return hash
}

func (tx *SafeTransaction) ParseMultiSendData() ([]*Output, error) {
	if tx.Operation != operationTypeDelegateCall {
		return nil, fmt.Errorf("invalid MultiSend operation: %d", tx.Operation)
	}
	if tx.Destination != common.HexToAddress(EthereumMultiSendAddress) {
		return nil, fmt.Errorf("invalid MultiSend destination: %s", tx.Destination.Hex())
	}
	if tx.Value == nil || tx.Value.Sign() != 0 {
		return nil, fmt.Errorf("invalid MultiSend value: %v", tx.Value)
	}
	multiSendData, err := unpackMultiSendData(tx.Data)
	if err != nil {
		return nil, err
	}

	var os []*Output
	for offset := 0; offset < len(multiSendData); {
		const metaHeaderLength = 1 + common.AddressLength + 32 + 32
		if len(multiSendData)-offset < metaHeaderLength {
			return nil, fmt.Errorf("truncated MultiSend entry at %d", offset)
		}

		operation := multiSendData[offset]
		offset++
		if operation != operationTypeCall {
			return nil, fmt.Errorf("invalid MultiSend inner operation at %d: %d", offset-1, operation)
		}

		to := common.BytesToAddress(multiSendData[offset : offset+common.AddressLength])
		offset += common.AddressLength
		if to == (common.Address{}) {
			return nil, fmt.Errorf("invalid MultiSend inner destination")
		}
		amount := new(big.Int).SetBytes(multiSendData[offset : offset+32])
		offset += 32
		dataLengthWord := multiSendData[offset : offset+32]
		offset += 32
		dataLength, err := boundedABIUint(dataLengthWord, len(multiSendData)-offset)
		if err != nil {
			return nil, fmt.Errorf("invalid MultiSend inner data length: %w", err)
		}
		data := multiSendData[offset : offset+dataLength]
		offset += dataLength

		switch dataLength {
		case 0:
			if amount.Sign() <= 0 {
				return nil, fmt.Errorf("invalid MultiSend native amount: %s", amount)
			}
			os = append(os, &Output{
				TokenAddress: EthereumEmptyAddress,
				Destination:  to.Hex(),
				Amount:       amount,
			})
		case 68:
			if amount.Sign() != 0 {
				return nil, fmt.Errorf("invalid MultiSend ERC20 value: %s", amount)
			}
			tokenOutputs, err := parseERC20Output(to, data)
			if err != nil {
				return nil, err
			}
			os = append(os, tokenOutputs[0])
		default:
			return nil, fmt.Errorf("invalid MultiSend inner data size: %d", dataLength)
		}
	}
	if len(os) == 0 {
		return nil, fmt.Errorf("empty MultiSend transaction")
	}
	return os, nil
}

func unpackMultiSendData(data []byte) ([]byte, error) {
	if len(data) < 68 {
		return nil, fmt.Errorf("truncated MultiSend data: %d", len(data))
	}
	if hex.EncodeToString(data[:4]) != functionMultiSend {
		return nil, fmt.Errorf("invalid MultiSend selector: %x", data[:4])
	}
	if new(big.Int).SetBytes(data[4:36]).Cmp(big.NewInt(32)) != 0 {
		return nil, fmt.Errorf("invalid MultiSend ABI offset")
	}
	dataLength, err := boundedABIUint(data[36:68], len(data)-68)
	if err != nil {
		return nil, fmt.Errorf("invalid MultiSend ABI length: %w", err)
	}
	paddedLength := (dataLength + 31) / 32 * 32
	if paddedLength > len(data)-68 || len(data) != 68+paddedLength {
		return nil, fmt.Errorf("invalid MultiSend padded length: %d", len(data))
	}
	for _, padding := range data[68+dataLength:] {
		if padding != 0 {
			return nil, fmt.Errorf("invalid MultiSend ABI padding")
		}
	}
	return data[68 : 68+dataLength], nil
}

func boundedABIUint(word []byte, maximum int) (int, error) {
	if len(word) != 32 {
		return 0, fmt.Errorf("invalid ABI word length: %d", len(word))
	}
	value := new(big.Int).SetBytes(word)
	if !value.IsUint64() || value.Uint64() > uint64(maximum) {
		return 0, fmt.Errorf("ABI value out of bounds: %s", value)
	}
	return int(value.Uint64()), nil
}

func (tx *SafeTransaction) GetEnableGuradData(observer string, timelock *big.Int) []byte {
	safeAbi, err := ga.JSON(strings.NewReader(abi.GnosisSafeMetaData.ABI))
	if err != nil {
		panic(err)
	}
	args, err := safeAbi.Pack(
		"setGuard",
		common.HexToAddress(EthereumSafeGuardAddress),
	)
	if err != nil {
		panic(err)
	}
	setGuardData := GetMetaTxData(common.HexToAddress(tx.SafeAddress), big.NewInt(0), args)

	guardAbi, err := ga.JSON(strings.NewReader(abi.MixinSafeGuardMetaData.ABI))
	if err != nil {
		panic(err)
	}
	args, err = guardAbi.Pack(
		"guardSafe",
		common.HexToAddress(observer),
		timelock,
	)
	if err != nil {
		panic(err)
	}
	guardSafeData := GetMetaTxData(common.HexToAddress(EthereumSafeGuardAddress), big.NewInt(0), args)

	data := []byte{}
	data = append(data, setGuardData...)
	data = append(data, guardSafeData...)
	abi, err := ga.JSON(strings.NewReader(abi.MultiSendMetaData.ABI))
	if err != nil {
		panic(err)
	}
	args, err = abi.Pack(
		"multiSend",
		data,
	)
	if err != nil {
		panic(err)
	}
	return args
}

func GetERC20TxData(receiver string, amount *big.Int) []byte {
	transferFnSignature := []byte("transfer(address,uint256)")
	hash := sha3.NewLegacyKeccak256()
	hash.Write(transferFnSignature)
	methodID := hash.Sum(nil)[:4]

	paddedAddress := common.LeftPadBytes(common.HexToAddress(receiver).Bytes(), 32)
	paddedAmount := common.LeftPadBytes(amount.Bytes(), 32)

	var data []byte
	data = append(data, methodID...)
	data = append(data, paddedAddress...)
	data = append(data, paddedAmount...)
	return data
}

func GetMultiSendData(outputs []*Output) []byte {
	metaTxsData := []byte{}
	for _, o := range outputs {
		destination, amount, data := o.Destination, o.Amount, []byte{}
		norm := NormalizeAddress(o.TokenAddress)
		if norm != "" {
			destination = norm
			amount = big.NewInt(0)
			data = GetERC20TxData(o.Destination, o.Amount)
		}
		data = GetMetaTxData(common.HexToAddress(destination), amount, data)
		metaTxsData = append(metaTxsData, data...)
	}

	abi, err := ga.JSON(strings.NewReader(abi.MultiSendMetaData.ABI))
	if err != nil {
		panic(err)
	}
	args, err := abi.Pack(
		"multiSend",
		metaTxsData,
	)
	if err != nil {
		panic(err)
	}
	return args
}

func GetMetaTxData(to common.Address, amount *big.Int, data []byte) []byte {
	dataLen := big.NewInt(int64(len(data)))

	var meta []byte
	meta = append(meta, byte(operationTypeCall))
	meta = append(meta, to.Bytes()...)
	meta = append(meta, common.LeftPadBytes(amount.Bytes(), 32)...)
	meta = append(meta, common.LeftPadBytes(dataLen.Bytes(), 32)...)
	meta = append(meta, data...)
	return meta
}

func SignTx(rawStr, privateStr string) (string, error) {
	rawb, err := hex.DecodeString(rawStr)
	if err != nil {
		rawb, err = base64.RawURLEncoding.DecodeString(rawStr)
		if err != nil {
			return "", err
		}
	}
	st, err := UnmarshalSafeTransaction(rawb)
	if err != nil {
		return "", err
	}
	private, err := crypto.HexToECDSA(privateStr)
	if err != nil {
		return "", err
	}
	hash, err := HashMessageForSignature(hex.EncodeToString(st.Message))
	if err != nil {
		return "", err
	}
	sig, err := crypto.Sign(hash, private)
	if err != nil {
		return "", err
	}
	sig = ProcessSignature(sig)
	return hex.EncodeToString(sig), nil
}

func ProcessSignature(signature []byte) []byte {
	// Golang returns the recovery ID in the last byte instead of v
	// v = 27 + rid
	signature[64] += 27
	// Sign with prefix
	signature[64] += 4
	return signature
}

func CheckTransactionPartiallySignedBy(raw, public string) bool {
	b, err := hex.DecodeString(raw)
	if err != nil {
		return false
	}
	st, err := UnmarshalSafeTransaction(b)
	if err != nil {
		return false
	}

	for _, sig := range st.Signatures {
		if sig != nil {
			err := VerifyMessageSignature(public, st.Message, sig)
			if err == nil {
				return true
			}
		}
	}
	return false
}

func CheckTransactionSignature(raw, public string, signature []byte) (bool, error) {
	b, err := hex.DecodeString(raw)
	if err != nil {
		return false, err
	}
	st, err := UnmarshalSafeTransaction(b)
	if err != nil {
		return false, err
	}
	err = VerifyMessageSignature(public, st.Message, signature)
	if err != nil {
		return false, err
	}
	return true, nil
}

func AddSignature(rpc, raw, public string, sig []byte) (string, error) {
	b, err := hex.DecodeString(raw)
	if err != nil {
		return "", err
	}
	st, err := UnmarshalSafeTransaction(b)
	if err != nil {
		return "", err
	}
	os, err := GetOwners(rpc, st.SafeAddress)
	if err != nil {
		return "", err
	}
	addr, err := ParseEthereumCompressedPublicKey(public)
	if err != nil {
		return "", err
	}
	for i, o := range os {
		if o.Cmp(*addr) == 0 {
			st.Signatures[i] = sig
		}
	}
	raw = hex.EncodeToString(st.Marshal())
	return raw, nil
}
